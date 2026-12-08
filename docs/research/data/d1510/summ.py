import json, sys, statistics
# summ.py res.json before after : instructions (G) and CPU medians, bytes equal?
r = json.load(open(sys.argv[1])); a, b = sys.argv[2], sys.argv[3]
print(f"{'workload':18} {'instr '+a:>10} {'instr '+b:>10} {'d instr':>8} {'cpu '+a:>8} {'cpu '+b:>8} {'d cpu':>7} {'cpumin d':>8} bytes")
for w, s in r['summary'].items():
    if a not in s or b not in s: continue
    rows = [x for x in r['samples'] if x['workload'] == w and x['rep'] >= 0]
    ba = {x['bytes'] for x in rows if x['tag'] == a}; bb = {x['bytes'] for x in rows if x['tag'] == b}
    ia, ib = s[a].get('instructions_median', 0) / 1e9, s[b].get('instructions_median', 0) / 1e9
    ca, cb = s[a]['cpu_median'], s[b]['cpu_median']
    ma, mb = s[a]['cpu_min'], s[b]['cpu_min']
    print(f"{w:18} {ia:10.3f} {ib:10.3f} {100*(ib-ia)/ia:+7.2f}% {ca:8.3f} {cb:8.3f} {100*(cb-ca)/ca:+6.1f}% {100*(mb-ma)/ma:+7.1f}% {'same' if ba == bb else 'DIFF'}")
