import sys, glob, collections
# cenagg.py FILES...: per model field, at loop-end: non-default boxes (sum), boxes, reads/writes per box (sum over inputs)
names = ["margin-block-start","margin-block-end","margin-inline-start","margin-inline-end","edges-block-start","edges-block-end","edges-inline-start","edges-inline-end","block-size","inline-size","border-block-start","border-block-end","border-inline-start","border-inline-end","min-inline","max-inline","min-block","max-block","border-box","justify","grid-x","grid-row","grid-rows","grid-w","base-first","base-last","slot","cold"]
nd = collections.Counter(); rd = collections.Counter(); wr = collections.Counter(); docs = collections.Counter()
boxes = 0; pe = {}
for fn in sys.argv[1:]:
    rows = 0
    for line in open(fn, errors='replace'):
        p = line.split()
        if len(p) > 4 and p[1] == 'pj-entry' and p[2] == 'boxes':
            boxes += int(p[3])
        if len(p) > 6 and p[1] in ('prelude-end', 'loop-end') and p[2] == 'model' and p[3] == 'f':
            f = int(p[4]); d = dict(zip(p[5::2], p[6::2]))
            n = int(d['nondefault'])
            if p[1] == 'prelude-end': pe[f] = n
            else: pe[f] = max(pe.get(f, 0), n)
        if len(p) > 6 and p[1] == 'run-end' and p[2] == 'model' and p[3] == 'f':
            f = int(p[4]); d = dict(zip(p[5::2], p[6::2]))
            rd[f] += int(d['reads']); wr[f] += int(d['writes'])
    for f, n in pe.items():
        nd[f] += n
        if n: docs[f] += 1
    pe.clear()
print("boxes", boxes, "inputs", len(sys.argv) - 1)
for f in range(28):
    print("%2d %-20s nondefault %9d (%6.2f%%) docs %3d reads/box %7.1f writes/box %5.2f" % (f, names[f], nd[f], 100.0 * nd[f] / max(boxes, 1), docs[f], rd[f] / max(boxes, 1), wr[f] / max(boxes, 1)))
