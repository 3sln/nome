"""usage: cmp.py <probe-binary> [cases.tsv]: run the cases, print each with ok/RED against column 4."""
import subprocess, sys
binary = sys.argv[1]
cases = sys.argv[2] if len(sys.argv) > 2 else 'scratchpad/d1457/final.tsv'
rows = [l.rstrip('\n').split('\t') for l in open(cases) if l.strip() and not l.startswith('#')]
inp = ''.join('\t'.join(r[:3]) + '\n' for r in rows)
out = subprocess.run([binary], input=inp, capture_output=True, text=True).stdout.splitlines()
got = dict(l.split('\t', 1) for l in out)
red = 0
for r in rows:
    g = got.get(r[0], '<missing>')
    ok = (g == r[3]) if len(r) > 3 else None
    if not ok:
        red += 1
    print(('ok  ' if ok else 'RED ') + r[0] + '\t' + g)
print('red', red, 'of', len(rows))
