#!/usr/bin/env python3
"""D1504: the share of a render that chapter speculation could parallelise.
Reads profbin output (threads.rs + instrument.py timers, thread CPU, inclusive,
main thread for the serial layout functions)."""
import sys, re, statistics as st, collections
for f in sys.argv[1:]:
    recs = []; cur = None
    for l in open(f):
        if l.startswith('round'):
            p = l.split(); d = dict(zip(p[0::2], p[1::2]))
            cur = {'k': int(d['threads']), 'wall': float(d['total-wall'])}; recs.append(cur)
        else:
            m = re.match(r'\s+(\S+)\s+([\d.]+) s', l)
            if m and cur is not None: cur[m.group(1)] = float(m.group(2))
    by = collections.defaultdict(list)
    for r in recs:
        page = (r['pj_page_local'] + r['rd_printed_frags_reusing'] + r['rd_printed_break']
                + r['rd_placements_in'] + r['rd_para_bands'])
        frame = r['fl_run'] + r['fg_bands']
        by[r['k']].append((r['wall'], page, frame))
    for k, v in sorted(by.items()):
        w = st.median(x[0] for x in v); P = st.median(x[1] for x in v); F = st.median(x[2] for x in v)
        print(f"{f.split('/')[-1]} threads {k} n={len(v)} wall {w:.3f}  page-path layout {P:.3f} ({100*P/w:.1f}%)"
              f"  frame-path layout {F:.3f} ({100*F/w:.1f}%)  ceiling@8 page-path saves {100*P*7/8/w:.1f}%"
              f"  (incl. frame path {100*(P+F)*7/8/w:.1f}%)")
