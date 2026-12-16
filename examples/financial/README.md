# Interim financial statement

See the [generator guide](../../docs/guide/generators.md) for the frame,
cursor and per-SDK entry points. Run a program with this directory as its
working directory. The Dart program takes the fixture directory and
output PDF path as its two arguments. The Babashka program reads the
`nome-pod` executable path from `NOME_POD`.

The ledger uses a tab-separated header and records with one field per
column. `rows.py` converts the same records to CSV or JSON Lines on stdout.
The Arrow IPC file contains the same fields as UTF-8 strings in 30-row
record batches. To regenerate that file with PyArrow installed:

~~~sh
python3 - <<'PY'
import csv
import pyarrow as pa

with open('ledger.tsv', encoding='utf-8', newline='') as source:
    table = pa.Table.from_pylist(list(csv.DictReader(source, delimiter='\t')))
with pa.ipc.new_file('ledger.arrow', table.schema) as output:
    output.write_table(table, max_chunksize=30)
PY
~~~

`bb docs --check` renders the Go, Rust, Java, C#, JS, C, C++, pod and CLI
programs against the packaged SDKs. `bb dart` runs the Dart program against
the native C bundle. Both check `output.sha256`.
