#!/usr/bin/env python3
"""D1942 (D1901's table.py): measurements.txt's run lines (those starting `l`) -> a markdown table (MB = 10^6 bytes; MiB = 2^20).
Live = Rust's joint heap + mapped-arena peak (both_MiB, D1895's sampler) when the probe
reports one, else the counting allocator's heap peak (Rust whole) or Go's 5 ms sampler."""
import re, sys
print('| Request | Widths | Host | Route | rc | Pages | CPU s | Wall s | ms/page | Pages/CPU-s | Instr G/page | Live MiB | Live MB/page | Footprint MiB | Max RSS MiB | RSS MB/page | SHA-256 (16) |')
print('|---:|---|---|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|')
for line in open(sys.argv[1]):
    if not line.startswith('l'): continue
    f = line.split(); kv = dict(re.findall(r'(\w+)=(\S+)', line))
    heaps = re.findall(r'peak_heap_MiB=([0-9.]+)', line)
    live = None
    if kv.get('both_MiB', 'na') not in ('na', ''): live = float(kv['both_MiB'])
    elif heaps: live = float(heaps[-1])
    req, widths = f[0][1:].split('-')
    pages = int(kv.get('pages', 0)); cpu = float(kv['cpu_s']); p = pages or None
    rss = float(kv['maxrss_MiB']); fp = float(kv['footprint_MiB']); ins = float(kv['instr_G'])
    per = lambda x: '%.3f' % (x * 1.048576 / p) if (p and x is not None) else '—'
    route = {'win': 'windowed', 'whole': 'whole'}[f[2]]
    host = {'rust': 'Rust', 'go': 'Go', 'cli': 'CLI'}[f[1]]
    rc = kv['rc'] + (' (killed at the RSS stop)' if kv.get('killed') == '1' else '')
    print(f"| {int(req):,} | {widths} | {host} | {route} | {rc} | {pages:,} | {cpu:.1f} | {float(kv['real_s']):,.0f} | {('%.1f' % (1000*cpu/p)) if p else '—'} | "
          f"{('%.0f' % (p/cpu)) if p else '—'} | {('%.3f' % (ins/p)) if p else '—'} | {format(live, ',.1f') if live else '—'} | {per(live)} | "
          f"{fp:,.0f} | {rss:,.0f} | {per(rss)} | `{kv['sha256'][:16]}` |")
