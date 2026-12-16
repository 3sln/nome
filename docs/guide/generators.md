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

By default nome memoises the chunks for the render. A second pass, such as
one after a language-resource request, can reuse the same answers. Set
`replayable` only if opening the cursor again yields the same frame and
chunks. A stable file is replayable. A one-shot stream or a query without a
stable snapshot should use the default. Nome currently drains rows at
expansion, so bounding the cursor's batch size controls its own memory
without promising a fixed render footprint.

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
