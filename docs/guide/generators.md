# Render a financial statement from a row cursor

The [financial statement example](../../examples/financial/) reads 120
ledger entries and renders a five-page interim report. The outer document
holds the title, running company name, page numbers and an empty
`<x-ledger></x-ledger>`. The frame holds the table, column headings, repeated
total and the sheet for the cells. Each cursor supplies the account rows in
order. The gate checks the rendered PDF against the recorded SHA-256
digest. [Document](../../examples/financial/index.html) ·
[Frame](../../examples/financial/frame.html) ·
[Digest](../../examples/financial/output.sha256)

## Register the cursor

Run an SDK example from the financial example directory with its SDK
installed as described in the corresponding language guide. The example
reads a tab-delimited export one record at a time. To use a database, open
its ordered query cursor in the same callback and give nome the row source
with the frame. Fetch in a stable order, using a consistent snapshot when
the ledger can change during a render. Escape text before embedding it in
markup.

| SDK | Program | Guide |
| --- | --- | --- |
| Go | [go.go](../../examples/financial/go.go) | [Go](go.md) |
| Rust | [rust.rs](../../examples/financial/rust.rs) | [Rust](rust.md) |
| Java | [Consumer.java](../../examples/financial/Consumer.java) | [Java](java.md) |
| C# | [Program.cs](../../examples/financial/Program.cs) | [C#](csharp.md) |
| JavaScript | [js.mjs](../../examples/financial/js.mjs) | [JS and Wasm](js.md) |
| C | [c.c](../../examples/financial/c.c) | [C](c.md) |
| C++ | [cpp.cpp](../../examples/financial/cpp.cpp) | [C++](cpp.md) |
| Pod | [pod.clj](../../examples/financial/pod.clj) | [Babashka pod](pod.md) |
| Dart | [ledger.dart](../../examples/financial/ledger.dart) | [Dart](dart.md) |

In the SDKs, split the frame at `<!--rows-->` and register an open callback
for `x-ledger` using the config's generator API. The open callback supplies
`head`, `tail` and the row source. Head leaves the parser inside
`<tbody>`. Each chunk supplies complete `<tr>` elements in that insertion
context. Tail closes the body and table. The resulting table lives in the
element's shadow root. Put its internal styles in the frame's `<style>`.
For a dynamic total, query the aggregate from the same snapshot as the
cursor and put that value in the footer when opening the frame.

Nome calls `next(want)` with a suggested number of rows per chunk. Fetch up
to that many complete records, return their markup, and signal end when
the cursor is exhausted. Close the cursor and any connections owned by it
in the close callback. Nome invokes close exactly once for each
successfully opened source, including after a failed pull or a limit
refusal. The pod client owns this loop and closes its source directly.
See the [generator contract](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698).

## When rows leave memory

For a stable ledger, set `replayable` and use the engine's single-call
render API. Use a writer if you also want to avoid keeping the PDF in
memory. The Go, Rust, Java and C# engines can then read a named-page
ledger in windows. Replayable JavaScript iterators can await each
fetch, and the CLI can use this path for a file source. Pod clients
can drive the
[window messages](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698).
Keep the snapshot open for the whole render. Nome may read it three
times, once for column widths, once for the page count and once to write
the file. The suggested batch size may change. Each open must reproduce
the frame and row content in order.

### Declare the column widths to skip a read

An automatic table's column widths depend on every row, so Nome reads
the rows once only to measure them. If the widths are known before the
first row, Nome skips that read and reads the source twice instead of
three times. On the owner's ledger this cut the generator's CPU from
2.8x to 2.1x the eager render on Go, and from 2.1x to 1.9x on Rust.
Memory stays flat. You can declare the widths in either of two ways:

- `table-layout: fixed` with a length or percentage `width` on the
  table. The columns then take their widths from the column elements
  and the header row, so put each width on a header cell (`<th
  style="width: 17mm">`). A column with no width shares the remaining
  space.
- An automatic table where every column has a length `width` in the
  header or footer, and every body cell either has no width or a width
  no larger. No row's content can be wider than its column's width:
  use `white-space: normal` for text that can wrap and widths that fit
  the widest number. If a row outgrows its width, Nome finds it while
  counting pages, before anything is written, and renders the ordinary
  way. The output is the same, but the render takes longer and uses
  more memory.

The PDF is the same bytes either way. The first read now also counts
the pages, so the rows are compared between the count and the write.
A replayable source that changes between those two reads fails the
render with `generator content changed on replay`, as any change does
for an automatic table.
`bench/stress/financial.py --widths fixed` (or `declared`) writes the
owner's ledger in each form.

The CLI uses the Rust helper `Engine::try_render_windows` with a
temporary output file. On `false` it discards that file and runs the
ordinary stages. Use `render_to` in applications to let the engine
handle the fallback. A writer can receive a prefix before a later
failure, so publish its output only after success.

Nome checks the replay promise. A replayable source must return
identical rows on every reopen: the same bytes, in the same order. Each
pass's rows are compared with the first pass's (a digest and length).
A mismatch is an error in your source, not something Nome repairs. In
any pass, on every host (Go, Rust, Java, C#, C and C++, Dart, the CLI,
JavaScript and the pod), `Render` and `RenderTo` alike fail with
`generator-failed` and the cause `generator content changed on replay`,
and nothing more is written. `Render` returns no PDF. `RenderTo` has
written nothing if the change showed before the write pass, and
otherwise your writer holds a prefix of one file, which you should
discard. If your rows cannot be reproduced exactly (a live query, a
clock, a random order), read them from a snapshot, or leave
`replayable` unset so that Nome opens the source once and keeps what it
needs.

The current fast path needs one empty host, a single table (automatic,
or fixed with a definite width),
one repeated header row and footer row, and rectangular text rows.
A window aims for 64 pages. Nome retries the unfinished page with more
rows and releases rows behind it. A cell that splits across pages
can make Nome retry several pages together. Honor the batch hint
to limit overshoot.
The PDF index, font data, your own source buffers and any in-memory
output still take space.

Explicit expansion, multiple hosts, unsupported styles or cell spans,
extra layout passes and the original pod expansion messages use the full
shadow. A trial can close early and reopen for this fallback. A one-shot
stream or query without a stable snapshot should keep the default
registration. On the four native engines an eligible one-shot render
opens once, saves text and class fields during measurement, then
reconstructs the later windows. This memo grows with the data. General
expansion and one-shot JS iterators still memoise chunks. Small batches
alone will not bound that memory.

`generated-bytes` counts the frame and generated markup in UTF-8 across all
generators in the document. It defaults to 1 GiB and can be set through the
SDK limits or, for example, `--limit generated-bytes=67108864` on the CLI.
Each chunk also spends `work`, and materialised nodes count against
`nodes`. Choose budgets appropriate to the report. A failure opening, reading or closing the
cursor is `generator-failed`, naming the tag and opening, chunk number or
closing. The SDK errors carry the original cause where the language supports
it. See the [limits reference](../limits.md).

## Run the CLI example

From the [example directory](../../examples/financial/), run `sh cli.sh`
with `nome` and Python on PATH. It renders three ways and compares the PDF
bytes. [CLI example](../../examples/financial/cli.sh)

~~~sh unverified: this command is run from cli.sh by bb docs --check
nome index.html -o out.pdf \
  --generator 'x-ledger=exec:["python3","rows.py","csv"]' \
  --rows-format csv --frame frame.html --row-template row.html
~~~

The second command changes the argument to `"jsonl"` and sets
`--rows-format jsonl`. The third uses `x-ledger=file:ledger.arrow` and
`--rows-format arrow` to read the included Arrow IPC file. The CLI splits
the frame at the marker and HTML-escapes each `{column}` substitution in
`row.html`. Use `x-ledger=-` or `x-ledger=stdin:` for a pipeline. Format,
frame and template options belong after their generator registration. CLI
file sources can reopen for another pass. Standard input and process
output are memoised. A nonzero process exit becomes `generator-failed`
with its status and the end of stderr. See the [CLI formats and
options](cli.md#generators-rows-from-a-file-standard-input-or-a-program).

### Run an existing database client

Nome uses the database client you install locally. `exec:` passes a JSON
array of arguments directly to the executable. Query aliases should match
the placeholders in the template. The following recipes assume a
`ledger` table or view with `code`, `name`, `q1`, `q2` and `total` columns
already formatted for display. Use a footer for the same selection when
using the sample frame with a different ledger.

SQLite emits CSV with column names when given `-header`.

~~~sh unverified: requires a local SQLite database with the example schema
nome index.html -o out.pdf \
  --generator 'x-ledger=exec:["sqlite3","-csv","-header","ledger.db","SELECT code, name, q1, q2, total FROM ledger ORDER BY code"]' \
  --rows-format csv --frame frame.html --row-template row.html
~~~

DuckDB's `-csv` mode sends the query result to stdout.

~~~sh unverified: requires DuckDB and a ledger.duckdb database
nome index.html -o out.pdf \
  --generator 'x-ledger=exec:["duckdb","-csv","-header","ledger.duckdb","-c","SELECT code, name, q1, q2, total FROM ledger ORDER BY code"]' \
  --rows-format csv --frame frame.html --row-template row.html
~~~

PostgreSQL's `psql --csv` emits the same columns. `ON_ERROR_STOP` gives
nome a nonzero status when the query fails.

~~~sh unverified: requires psql and access to the ledger database
nome index.html -o out.pdf \
  --generator 'x-ledger=exec:["psql","-X","--csv","-v","ON_ERROR_STOP=1","-d","ledger","-c","SELECT code, name, q1, q2, total FROM ledger ORDER BY code"]' \
  --rows-format csv --frame frame.html --row-template row.html
~~~
