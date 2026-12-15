#!/usr/bin/env python3
"""Writes the Arrow fixtures `bb cli` reads (BG3b, D1706) with pyarrow -- a
reference writer, not nome's -- and the cells each row must show, derived
from pyarrow's own values by the rules docs/guide/cli.md states (integers and
decimals exactly, floats shortest round-trip (no `.0`), dates and times ISO 8601, a
zoned timestamp as a UTC instant with `Z`, booleans true/false, binary as
hex, null as nothing). Not run by any gate (pyarrow is not a dependency);
run it again only to change the fixtures:

    python3 -m venv /tmp/v && /tmp/v/bin/pip install pyarrow
    /tmp/v/bin/python test/generators/make-arrow.py
"""
import datetime as dt, decimal, json
from pathlib import Path
import pyarrow as pa

HERE = Path(__file__).resolve().parent
D = decimal.Decimal
utc = dt.timezone.utc
cols = {
    'id': pa.array([1, 2, 3, 4, 5], pa.int64()),
    'small': pa.array([-128, None, 0, 127, 7], pa.int8()),
    'big': pa.array([18446744073709551615, 0, None, 1, 42], pa.uint64()),
    'name': pa.array(['Ærø & Co', 'line one\nline two', '<b>"quoted"</b>', None, "O'Brien, 東京"], pa.string()),
    'amount': pa.array([D('1234.50'), D('-0.05'), None, D('9999999999.99'), D('0.00')], pa.decimal128(12, 2)),
    'wide': pa.array([D('-123456789012345678901234567890.123456'), D('1'), D('0'), None, D('5.5')], pa.decimal256(40, 6)),
    'day': pa.array([dt.date(2026, 12, 15), dt.date(1969, 12, 31), dt.date(1, 1, 1), None, dt.date(2000, 2, 29)], pa.date32()),
    'at': pa.array([dt.datetime(2026, 12, 15, 8, 30, 0, 123456, utc), dt.datetime(1970, 1, 1, tzinfo=utc), None,
                    dt.datetime(1999, 12, 31, 23, 59, 59, 500000, utc), dt.datetime(2026, 1, 2, 3, 4, 5, tzinfo=utc)],
                   pa.timestamp('us', tz='UTC')),
    'local': pa.array([dt.datetime(2026, 12, 15, 8, 30), None, dt.datetime(2026, 6, 1, 0, 0, 0, 1000),
                       dt.datetime(2026, 6, 1), dt.datetime(2026, 6, 1, 12)], pa.timestamp('ms')),
    'ratio': pa.array([3.25, -0.1, None, 12345.678, 0.0], pa.float64()),
    'single': pa.array([0.1, 1.5, None, -2.0, 100.25], pa.float32()),
    'ok': pa.array([True, False, None, True, False], pa.bool_()),
    'blob': pa.array([b'\x00\xff', b'', None, b'abc', b'\x10'], pa.binary()),
    'clock': pa.array([dt.time(8, 30), dt.time(23, 59, 59, 999999), None, dt.time(0, 0, 0, 1), dt.time(12)], pa.time64('us')),
    'region': pa.array(['north', 'south', 'north', None, 'east']).dictionary_encode(),
    'note': pa.array(['', 'x', None, 'z' * 3, 'ü'], pa.large_string()),
    'nothing': pa.nulls(5),
}
table = pa.table(cols)


def frac(us, digits):
    if not us: return ''
    return '.' + f'{us:0{digits}d}'.rstrip('0')


def cell(v, ty):
    if v is None: return ''
    if pa.types.is_boolean(ty): return 'true' if v else 'false'
    if pa.types.is_integer(ty): return str(v)
    if ty == pa.float32():
        # Its own shortest round-trip text, as a float32 (not its widened double's).
        import struct
        f32 = struct.unpack('<f', struct.pack('<f', v))[0]
        for p in range(1, 10):
            t = repr(float(f'{f32:.{p}g}'))
            if struct.unpack('<f', struct.pack('<f', float(t)))[0] == f32: return t.removesuffix('.0')
    # Shortest round-trip, an integral value without `.0` (as JavaScript writes it).
    if pa.types.is_floating(ty): return repr(float(v)).removesuffix('.0')
    if pa.types.is_decimal(ty): return str(v)
    if pa.types.is_date(ty): return v.isoformat()
    if pa.types.is_timestamp(ty):
        z = 'Z' if ty.tz else ''
        if ty.tz: v = v.astimezone(utc)
        digits = {'s': 0, 'ms': 3, 'us': 6, 'ns': 9}[ty.unit]
        f = v.microsecond if digits == 6 else v.microsecond // 1000 if digits == 3 else 0
        return v.strftime('%Y-%m-%dT%H:%M:%S') + frac(f, digits) + z
    if pa.types.is_time(ty): return v.strftime('%H:%M:%S') + frac(v.microsecond, 6)
    if pa.types.is_binary(ty): return v.hex()
    if pa.types.is_dictionary(ty): return str(v)
    return str(v)


rows = []
for i in range(table.num_rows):
    rows.append([cell(table.column(n)[i].as_py(), table.schema.field(n).type) for n in table.column_names])
# Two record batches (rows 0-2, 3-4), so a reader must cross a batch boundary.
batches = table.to_batches(max_chunksize=3)
with pa.OSFile(str(HERE / 'cells.arrows'), 'wb') as sink:
    with pa.ipc.new_stream(sink, table.schema) as w:
        for b in batches: w.write_batch(b)
with pa.OSFile(str(HERE / 'cells.arrow'), 'wb') as sink:
    with pa.ipc.new_file(sink, table.schema) as w:
        for b in batches: w.write_batch(b)
(HERE / 'cells.expected.json').write_text(json.dumps({'columns': table.column_names, 'rows': rows}, ensure_ascii=False, indent=1) + '\n')
print(len(rows), 'rows,', len(table.column_names), 'columns')
