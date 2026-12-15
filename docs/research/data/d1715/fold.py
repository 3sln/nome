import sys, re, collections
# go tool pprof -traces output -> sum by the first DEPTH non-port frames
txt = open(sys.argv[1]).read()
blocks = re.split(r'\n-+\+-+', txt)
agg = collections.Counter()
depth = int(sys.argv[2]) if len(sys.argv) > 2 else 2
for b in blocks:
    lines = [l for l in b.strip().split("\n") if l.strip() and not l.strip().startswith("bytes:")]
    if not lines:
        continue
    m = re.match(r'\s*([\d.]+)(\w+)\s+(.*)', lines[0])
    if not m:
        continue
    v = float(m.group(1)) * {'kB': 1 / 1024, 'MB': 1, 'GB': 1024, 'B': 1 / 1048576}[m.group(2)]
    frames = [m.group(3).strip()] + [l.strip() for l in lines[1:]]
    frames = [f for f in frames if not f.startswith('nome/port.') and not f.startswith('runtime.')]
    key = ' < '.join(f.replace('nome/', '') for f in frames[:depth])
    agg[key] += v
tot = sum(agg.values())
print('total %.1f MB' % tot)
for k, v in agg.most_common(int(sys.argv[3]) if len(sys.argv) > 3 else 40):
    print('%8.1f MB  %s' % (v, k))
