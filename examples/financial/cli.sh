#!/bin/sh
set -eu
nome index.html -o out.pdf \
  --generator 'x-ledger=exec:["python3","rows.py","csv"]' \
  --rows-format csv --frame frame.html --row-template row.html
nome index.html -o jsonl.pdf \
  --generator 'x-ledger=exec:["python3","rows.py","jsonl"]' \
  --rows-format jsonl --frame frame.html --row-template row.html
nome index.html -o arrow.pdf \
  --generator x-ledger=file:ledger.arrow \
  --rows-format arrow --frame frame.html --row-template row.html
cmp out.pdf jsonl.pdf
cmp out.pdf arrow.pdf
