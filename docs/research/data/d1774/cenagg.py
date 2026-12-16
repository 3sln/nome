import sys, glob, os, collections
# cenagg.py DIR [tag]: aggregate census-*.txt lines of every input in DIR.
# Per field: boxes non-default (sum over inputs, at the tag), inputs with any, reads/writes/changes.
d = sys.argv[1]
tags = sys.argv[2].split(',') if len(sys.argv) > 2 else ['prelude-end', 'loop-end']
arenas = ['model', 'facts', 'texts']
nd = collections.defaultdict(int)     # (tag, arena, f) -> boxes non-default (max over tags of an input when tag=any)
docs = collections.defaultdict(int)
rows = collections.defaultdict(int)
dflt = {}
rd = collections.defaultdict(int); wr = collections.defaultdict(int); ch = collections.defaultdict(int)
ninputs = 0
for p in sorted(glob.glob(os.path.join(d, '*.txt'))):
    if p.endswith('index.txt'):
        continue
    lines = open(p, errors='replace').read().split('\n')
    seen = False
    per = {}
    for ln in lines:
        w = ln.split()
        if len(w) < 4 or w[0] != 'census':
            continue
        tag, ar = w[1], w[2]
        if w[3] == 'rows':
            rows[(tag, ar)] += int(w[4])
            seen = True
            continue
        if w[3] != 'f':
            continue
        f = int(w[4]); kv = dict(zip(w[5::2], w[6::2]))
        n = int(kv['nondefault'])
        nd[(tag, ar, f)] += n
        if n > 0:
            docs[(tag, ar, f)] += 1
        dflt[(ar, f)] = kv['default']
        if ar == 'model' and tag == 'loop-end':
            rd[f] += int(kv['reads']); wr[f] += int(kv['writes']); ch[f] += int(kv['changes'])
    if seen:
        ninputs += 1
print('inputs', ninputs)
for ar in arenas:
    stride = {'model': 69, 'facts': 18, 'texts': 12}[ar]
    print('==', ar, ' '.join('%s rows %d' % (t, rows[(t, ar)]) for t in tags))
    for f in range(stride):
        cols = []
        for t in tags:
            r = rows[(t, ar)] or 1
            cols.append('%s %d (%.2f%%) in %d' % (t, nd[(t, ar, f)], 100.0 * nd[(t, ar, f)] / r, docs[(t, ar, f)]))
        extra = ''
        if ar == 'model':
            r = rows[('loop-end', ar)] or 1
            extra = ' reads/box %.1f writes/box %.2f changes/box %.2f' % (rd[f] / r, wr[f] / r, ch[f] / r)
        print('%2d default %s | %s%s' % (f, dflt.get((ar, f), '?'), ' | '.join(cols), extra))
