"""For PDFs with no text: compare page content-stream operators.
Same operator sequence required; report the set of (dx, dy) applied to
coordinate pairs of m/l/c/re/cm operands and Tm/cm translations."""
import json, re, subprocess, sys
from collections import Counter
from pathlib import Path


def streams(p):
    raw = subprocess.run(['qpdf', '--qdf', '--object-streams=disable', '--stream-data=uncompress', str(p), '-'],
                         capture_output=True).stdout
    out = []
    for m in re.finditer(rb'stream\n(.*?)endstream', raw, re.S):
        s = m.group(1)
        if re.search(rb'\b(m|l|re|cm|Tm|f|S|Do)\n', s):
            out.append(s.decode('latin1'))
    return out


def ops(s):
    toks = re.findall(r'\[[^\]]*\]|\([^)]*\)|<[^>]*>|/\S+|[-0-9.]+|[A-Za-z*\'"]+', s)
    res, args = [], []
    for t in toks:
        if re.fullmatch(r'[-0-9.]+', t):
            args.append(float(t))
        else:
            res.append((t, tuple(args))); args = []
    return res


def main():
    before, after = Path(sys.argv[1]), Path(sys.argv[2])
    rows = json.load(open(sys.argv[3]))['rows']
    tally = Counter()
    for r in rows:
        if r['class'] != 'translate8' or r['top_vectors']:
            continue
        b, a = streams(before / r['doc']), streams(after / r['doc'])
        ob = [o for s in b for o in ops(s)]
        oa = [o for s in a for o in ops(s)]
        if [o[0] for o in ob] != [o[0] for o in oa]:
            tally['operator sequence differs'] += 1
            print('OPS', r['doc'])
            continue
        vec = Counter()
        for (op, x), (_, y) in zip(ob, oa):
            if x == y:
                continue
            if op in ('m', 'l') and len(x) == 2:
                vec[(round(y[0] - x[0], 3), round(y[1] - x[1], 3))] += 1
            elif op == 're':
                vec[(round(y[0] - x[0], 3), round(y[1] - x[1], 3), 're-size-same' if x[2:] == y[2:] else 're-size-diff')] += 1
            elif op in ('cm', 'Tm'):
                vec[(op, round(y[4] - x[4], 3), round(y[5] - x[5], 3))] += 1
            else:
                vec[(op, 'other')] += 1
        key = tuple(sorted(vec, key=str))
        tally[str(key)[:120]] += 1
    for k, n in tally.most_common():
        print(n, k)


main()
