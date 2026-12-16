"""Stream the example ledger to the CLI in CSV or JSON Lines."""
import csv
import json
from pathlib import Path
import sys


def main():
    if sys.argv[1:] not in [['csv'], ['jsonl']]:
        raise SystemExit('usage: rows.py csv|jsonl')
    with Path(__file__).with_name('ledger.tsv').open(encoding='utf-8', newline='') as source:
        rows = csv.DictReader(source, delimiter='\t')
        if sys.argv[1] == 'csv':
            writer = csv.DictWriter(sys.stdout, rows.fieldnames, lineterminator='\n')
            writer.writeheader()
            writer.writerows(rows)
        else:
            for row in rows:
                print(json.dumps(row, ensure_ascii=False))


if __name__ == '__main__':
    main()
