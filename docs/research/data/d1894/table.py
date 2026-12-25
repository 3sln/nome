#!/usr/bin/env python3
"""D1894: measurements.txt -> a markdown table (MB = 10^6 bytes; MiB = 2^20)."""
import re, sys
rows = []
for line in open(sys.argv[1]):
    if line.startswith('#') or not line.strip(): continue
    f = line.split()
    kv = dict(re.findall(r'(\w+)=(\S+)', line))
    heaps = re.findall(r'peak_heap_MiB=([0-9.]+)', line)
    heap = float(heaps[-1]) if heaps else None
    pages = int(kv.get('pages', 0)); cpu = float(kv['cpu_s'])
    rows.append((f[0], f[1], f[2], kv, pages, cpu, heap))
print('| Input | Host | Route | rc | Pages | CPU s | CPU ms/page | Pages/CPU-s | Peak live MiB | Live MB/page | Max RSS MiB | RSS MB/page | Footprint MiB | Instr G/page | SHA-256 (16) |')
print('|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|')
for lab, host, form, kv, pages, cpu, heap in rows:
    rss = float(kv['maxrss_MiB']); fp = float(kv['footprint_MiB']); ins = float(kv['instr_G'])
    p = pages or None
    def per(x): return '%.3f' % (x * 1.048576 / p) if (p and x is not None) else '—'
    route = {'win': 'windowed (default)', 'whole': 'whole (forced)'}[form]
    rc = kv['rc'] + (' killed' if kv.get('killed') == '1' else '')
    print(f"| {lab} | {host} | {route} | {rc} | {pages:,} | {cpu:.1f} | {('%.1f' % (1000*cpu/p)) if p else '—'} | {('%.0f' % (p/cpu)) if p else '—'} | "
          f"{('%.1f' % heap) if heap else '—'} | {per(heap)} | {rss:,.0f} | {per(rss)} | {fp:,.0f} | {('%.3f' % (ins/p)) if p else '—'} | {kv['sha256'][:16]} |")
