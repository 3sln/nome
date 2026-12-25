#!/usr/bin/env python3
"""D1894: read a PDF from a path (a FIFO is fine) in chunks; print sha256, bytes and the
count of page objects (`/Type /Page` not followed by `s`). Nothing is stored."""
import hashlib, re, sys
h = hashlib.sha256(); n = 0; pages = 0; tail = b''
pat = re.compile(rb'/Type\s*/Page(?![A-Za-z])')
with open(sys.argv[1], 'rb') as f:
    while True:
        b = f.read(1 << 22)
        if not b: break
        h.update(b); n += len(b)
        buf = tail + b
        cut = max(0, len(buf) - 16)
        # count matches that start before `cut`; the rest are re-seen with the next chunk
        pages += sum(1 for m in pat.finditer(buf) if m.start() < cut)
        tail = buf[cut:]
pages += len(pat.findall(tail))
print(f'sha256={h.hexdigest()} bytes={n} pages={pages}')
