#!/usr/bin/env python3
"""bench/stress/scale.py -- the doubling harness: where does a feature stop scaling linearly? (B21 ST17, D1650)

Renders each `scalegen.py` kind at N, 2N, 4N, 8N on the Rust CLI (primary)
and the Go module, one process a render, 1 thread, under `/usr/bin/time -l`,
and records CPU (user+sys), wall, max RSS, peak footprint, instructions
retired, pages and PDF size. The report gives every step's growth exponent,
log2(value at 2N / value at N): 1.0 is linear, 2.0 quadratic. A step whose
instructions exponent (CPU when instructions are missing) or footprint
exponent, or PDF-size exponent, exceeds 1.15 is FLAGGED. Flagged cases are profiled at N and 8N with
`profile.py` and `growth` ranks the kin functions whose time per unit grows.

    scale.py build --work DIR                   # profile.py's builds + a Go render CLI
    scale.py run --work DIR --out R.jsonl [--kinds a,b] [--hosts rust,go]
                 [--steps 4] [--n KIND=N ...] [--cap-mb 5000] [--timeout 900] [--jobs 2]
    scale.py report R.jsonl [--md]              # exponents and flags
    scale.py profile --work DIR --kind K [--host rust] [--n N] [--mult 8]
    scale.py growth A.folded B.folded --units-a N --units-b M [--top 25]

`run` appends one JSON line a render and skips renders already in the file,
so it resumes. A step is skipped when the footprint it projects (the last
step's ratio applied once more, at least 2x) passes `--cap-mb`, or after a
step timed out or failed. A render the default `work` limit refuses (D1620's
gas: layout that grows faster than the document) is recorded and rendered
again with `work` raised, so the exponents still come out; the refusal is
itself a finding. The baseline kind `empty` (one short paragraph) gives each
host's fixed cost; the report also shows exponents net of it.

CPU time is the headline on a loaded machine; instructions retired are the
least load-dependent figure and decide the flags. Method and findings:
docs/research/scale-hunt-2026-12.md.
"""
import argparse
import collections
import importlib.util
import json
import math
import os
import re
import subprocess
import sys
import threading
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
FLAG = 1.15
LIMITS = {'nodes': '100000000', 'stage-ms': '2000000000'}
WORK_RAISED = '100000'


def load_mod(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


gen = load_mod('scalegen', HERE / 'scalegen.py')

GO_RENDER = r'''package main

// D1650's Go render CLI: Engine.Render, 1 thread, settings and limits from
// NAME=VALUE arguments (limit:NAME=N for a limit).
import (
	"fmt"
	"os"
	"strconv"
	"strings"

	nomeapi "nome/nome"
)

func main() {
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	cfg := nomeapi.NewConfig()
	for _, a := range os.Args[3:] {
		k, v, _ := strings.Cut(a, "=")
		if strings.HasPrefix(k, "limit:") {
			n, _ := strconv.Atoi(v)
			cfg.Limit(k[6:], int32(n))
		} else {
			cfg.Setting(k, v)
		}
	}
	eng, err := nomeapi.New(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nome-go:", err)
		os.Exit(2)
	}
	pdf, err := eng.Render(string(src), nomeapi.Medium{Inline: 794 * 64, FirstRoom: 1123 * 64, NextRoom: 1123 * 64})
	if err != nil {
		fmt.Fprintln(os.Stderr, "nome-go:", err)
		os.Exit(1)
	}
	os.WriteFile(os.Args[2], pdf, 0o644)
}
'''


def cmd_build(a):
    work = Path(a.work).resolve()
    subprocess.run([sys.executable, str(HERE / 'profile.py'), 'build', '--work', str(work), '--hosts', a.hosts],
                   check=True)
    if 'go' in a.hosts:
        tree = work / 'go-src'
        (tree / 'main.go').write_text(GO_RENDER)
        env = dict(os.environ, GOCACHE=os.environ.get('GOCACHE', str(ROOT / '.cache/go-build')))
        subprocess.run(['go', 'build', '-o', str(work / 'nome-go-render'), '.'], cwd=tree, env=env, check=True)
        print('go render:', work / 'nome-go-render')


# ---------------------------------------------------------------------------
# One render

def time_l(text):
    g = lambda pat: float(m.group(1)) if (m := re.search(pat, text)) else 0.0
    return {'wall_s': g(r'([0-9.]+) real'), 'cpu_s': round(g(r'([0-9.]+) user') + g(r'([0-9.]+) sys'), 3),
            'rss_mb': round(g(r'(\d+)\s+maximum resident set size') / 1048576, 1),
            'footprint_mb': round(g(r'(\d+)\s+peak memory footprint') / 1048576, 1),
            'instructions_g': round(g(r'(\d+)\s+instructions retired') / 1e9, 3)}


def npages(pdf):
    p = subprocess.run(['qpdf', '--show-npages', str(pdf)], capture_output=True, text=True)
    return int(p.stdout.strip() or 0) if p.returncode == 0 else 0


def command(work, host, inp, pdf, settings, limits):
    if host == 'rust':
        cmd = [str(work / 'nome'), str(inp), '-o', str(pdf), '--threads', '1']
        for k, v in limits.items():
            cmd += ['--limit', f'{k}={v}']
        for k, v in settings.items():
            cmd += ['--setting', f'{k}={v}']
        return cmd
    return ([str(work / 'nome-go-render'), str(inp), str(pdf)] + [f'limit:{k}={v}' for k, v in limits.items()]
            + [f'{k}={v}' for k, v in settings.items()])


def render(work, host, inp, pdf, settings, limits, timeout):
    tfile = Path(str(pdf) + '.time')
    cmd = ['/usr/bin/time', '-l', '-o', str(tfile)] + command(work, host, inp, pdf, settings, limits)
    l0 = os.getloadavg()[0]
    p = subprocess.Popen(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, text=True)
    try:
        _, err = p.communicate(timeout=timeout)
        rc = p.returncode
    except subprocess.TimeoutExpired:
        # /usr/bin/time's child is ours; stop it, then time itself
        kids = subprocess.run(['pgrep', '-P', str(p.pid)], capture_output=True, text=True).stdout.split()
        for k in kids:
            try:
                os.kill(int(k), 9)
            except OSError:
                pass
        p.kill()
        _, err = p.communicate()
        rc = 'timeout'
    r = {'rc': rc, 'load0': round(l0, 1), 'load1': round(os.getloadavg()[0], 1), 'err': (err or '').strip()[-400:]}
    if tfile.exists():
        r.update(time_l(tfile.read_text()))
        tfile.unlink()
    r['pages'] = npages(pdf) if rc == 0 else 0
    r['pdf_mb'] = round(pdf.stat().st_size / 1048576, 2) if rc == 0 and pdf.exists() else 0
    pdf.unlink(missing_ok=True)
    return r


def series(a, work, kind, host, n0, done, out, lock):
    _, unit, _, settings, klimits = gen.KINDS[kind] if kind != 'empty' else (None, 'doc', 1, {}, {})
    prev = []
    for step in range(a.steps):
        n = n0 * (2 ** step)
        key = (kind, host, n)
        if key in done:
            prev.append(done[key])
            continue
        if prev:
            last = prev[-1]
            if last.get('rc') != 0:
                break
            fp = last.get('footprint_mb', 0)
            ratio = max(2.0, fp / prev[-2]['footprint_mb']) if len(prev) > 1 and prev[-2].get('footprint_mb') else 2.0
            if fp * ratio > a.cap_mb:
                rec = {'kind': kind, 'host': host, 'n': n, 'step': step, 'unit': unit, 'rc': 'skipped',
                       'note': f'projected footprint {fp * ratio:.0f} MB > cap {a.cap_mb} MB'}
                with lock:
                    out.write(json.dumps(rec) + '\n')
                    out.flush()
                break
        inp = work / 'inputs' / f'{kind}-{n}.html'
        inp.parent.mkdir(exist_ok=True)
        with lock:
            if not inp.exists():
                inp.write_text(gen.generate(kind, n) if kind != 'empty' else '<!DOCTYPE html><p>x</p>')
        pdf = work / 'pdf' / f'{kind}-{host}-{n}.pdf'
        pdf.parent.mkdir(exist_ok=True)
        limits = dict(LIMITS, **klimits)
        r = render(work, host, inp, pdf, settings, limits, a.timeout)
        note = ''
        if r['rc'] not in (0, 'timeout') and re.search(r'\bwork\b', r['err']):
            note = 'default work limit refused: ' + r['err'][-200:]
            r = render(work, host, inp, pdf, settings, dict(limits, work=WORK_RAISED), a.timeout)
        rec = dict({'kind': kind, 'host': host, 'n': n, 'step': step, 'unit': unit,
                    'input_mb': round(inp.stat().st_size / 1048576, 2), 'note': note}, **r)
        with lock:
            out.write(json.dumps(rec) + '\n')
            out.flush()
            print(f"{kind:13} {host:4} n={n:<7} rc={r['rc']} cpu={r.get('cpu_s')} ins={r.get('instructions_g')}G "
                  f"fp={r.get('footprint_mb')}MB pages={r.get('pages')} load={r['load0']}", flush=True)
        prev.append(rec)
        if r['rc'] != 0:
            break


def read_results(path):
    done = {}
    if Path(path).exists():
        for l in open(path):
            if l.strip():
                r = json.loads(l)
                done[(r['kind'], r['host'], r['n'])] = r
    return done


def cmd_run(a):
    work = Path(a.work).resolve()
    kinds = a.kinds.split(',') if a.kinds else ['empty'] + list(gen.KINDS)
    hosts = a.hosts.split(',')
    ns = dict(kv.split('=') for kv in a.n)
    done = read_results(a.out)
    lock = threading.Lock()
    jobs = [(k, h, int(ns.get(k, gen.KINDS[k][2] if k != 'empty' else 1))) for k in kinds for h in hosts]
    with open(a.out, 'a') as out:
        q = list(jobs)

        def worker():
            while True:
                with lock:
                    if not q:
                        return
                    k, h, n0 = q.pop(0)
                steps = a.steps
                if k == 'empty':
                    a2 = argparse.Namespace(**vars(a))
                    a2.steps = 1
                    series(a2, work, k, h, n0, done, out, lock)
                else:
                    series(a, work, k, h, n0, done, out, lock)
        ts = [threading.Thread(target=worker) for _ in range(a.jobs)]
        for t in ts:
            t.start()
        for t in ts:
            t.join()


# ---------------------------------------------------------------------------
# Report

def expo(a, b):
    return math.log2(b / a) if a and b and a > 0 and b > 0 else None


def fmt_e(e, flag=True):
    if e is None:
        return '-'
    return f'{e:.2f}' + ('*' if flag and e > FLAG else '')


def analyse(results):
    by = collections.defaultdict(list)
    base = {}
    for r in results.values():
        if r['kind'] == 'empty':
            if r.get('rc') == 0:
                base[r['host']] = r
            continue
        by[(r['kind'], r['host'])].append(r)
    rows = []
    for (kind, host), rs in sorted(by.items(), key=lambda kv: (list(gen.KINDS).index(kv[0][0]), kv[0][1])):
        rs = sorted(rs, key=lambda r: r['n'])
        ok = [r for r in rs if r.get('rc') == 0]
        b = base.get(host, {})
        steps = []
        for x, y in zip(ok, ok[1:]):
            d = {}
            for f in ('instructions_g', 'cpu_s', 'footprint_mb', 'pdf_mb', 'pages'):
                d[f] = expo(x.get(f), y.get(f))
                bx, by_ = x.get(f, 0) - b.get(f, 0), y.get(f, 0) - b.get(f, 0)
                d[f + '_net'] = expo(bx, by_) if f != 'pages' and bx > 0 and by_ > 0 else None
            steps.append(d)
        primary = 'instructions_g' if ok and all(r.get('instructions_g') for r in ok) else 'cpu_s'
        flags = [f for f in (primary, 'footprint_mb', 'pdf_mb') if any((s[f] or 0) > FLAG for s in steps)]
        rows.append({'kind': kind, 'host': host, 'runs': rs, 'ok': ok, 'steps': steps, 'primary': primary,
                     'flags': flags, 'notes': sorted({r['note'] for r in rs if r.get('note') and r.get('rc') == 0}),
                     'fail': [r for r in rs if r.get('rc') != 0]})
    return rows, base


def cmd_report(a):
    rows, base = analyse(read_results(a.results))
    o = []
    for h, b in sorted(base.items()):
        o.append(f'baseline ({h}, empty document): {b["cpu_s"]} s CPU, {b["instructions_g"]} G instructions, '
                 f'{b["footprint_mb"]} MB footprint')
    if a.md:
        o.append('')
        o.append('| case | host | N (unit) | pages at N..8N | CPU s at N..8N | instr. exponents | CPU exponents | '
                 'footprint MB at N..8N | footprint exponents | PDF exponents | flag |')
        o.append('| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |')
    for r in rows:
        ok, st = r['ok'], r['steps']
        n0 = r['runs'][0]['n']
        pages = '/'.join(str(x['pages']) for x in ok)
        cpu = '/'.join(f"{x['cpu_s']:.1f}" for x in ok)
        fp = '/'.join(f"{x['footprint_mb']:.0f}" for x in ok)
        ei = ' '.join(fmt_e(s['instructions_g']) for s in st)
        ec = ' '.join(fmt_e(s['cpu_s'], False) for s in st)
        ef = ' '.join(fmt_e(s['footprint_mb']) for s in st)
        epdf = ' '.join(fmt_e(s['pdf_mb']) for s in st)
        fl = ', '.join({'footprint_mb': 'memory', 'pdf_mb': 'PDF size'}.get(f, 'CPU') for f in r['flags']) or '-'
        extra = '; '.join([f"{x['n']}: {x['rc']} {x.get('note') or x.get('err', '')[:80]}" for x in r['fail']]
                          + [n[:80] for n in r['notes']])
        if a.md:
            o.append(f"| {r['kind']} | {r['host']} | {n0:,} {r['runs'][0]['unit']} | {pages} | {cpu} | {ei} | {ec} | {fp} | "
                     f"{ef} | {epdf} | {fl}{' (' + extra + ')' if extra else ''} |")
        else:
            o.append(f"{r['kind']:13} {r['host']:4} N={n0:<6} pages {pages:<18} cpu {cpu:<22} "
                     f"e(ins) {ei:<20} e(cpu) {ec:<16} fp {fp:<16} e(fp) {ef:<18} e(pdf) {epdf:<16} {fl} {extra}")
            net = ' '.join(fmt_e(s['instructions_g_net']) for s in st)
            netf = ' '.join(fmt_e(s['footprint_mb_net']) for s in st)
            o.append(f"{'':18} net of baseline: e(ins) {net}   e(fp) {netf}")
    print('\n'.join(o))


# ---------------------------------------------------------------------------
# Profiles and growth

def incl_by_kin(folded, prof):
    mp = prof.Mapper()
    incl, selfk, info = collections.Counter(), collections.Counter(), {}
    total = 0
    for stack, n in folded.items():
        total += n
        mapped = [mp.map(s) for s in stack]
        seen = set()
        for name, mod, k in mapped:
            info[name] = (mod, k)
            if name not in seen:
                incl[name] += n
                seen.add(name)
        owner = next((name for name, mod, k in reversed(mapped)
                      if mod not in ('port', '<runtime>', '<libc>', '<std>', '<other>')), mapped[-1][0] if mapped else '?')
        selfk[owner] += n
    return incl, selfk, info, total


def growth(fa, fb, ua, ub, top=25):
    """Rank kin functions by the time 8N spends beyond N's per-unit rate: b - a * (ub/ua)."""
    prof = load_mod('nome_profile', HERE / 'profile.py')
    A, B = prof.read_folded(fa), prof.read_folded(fb)
    ia, sa, infa, ta = incl_by_kin(A, prof)
    ib, sb, infb, tb = incl_by_kin(B, prof)
    k = ub / ua
    o = [f'growth: {fa} ({ua} units, {ta} ms) -> {fb} ({ub} units, {tb} ms); linear predicts {ta * k:.0f} ms, '
         f'excess {tb - ta * k:+.0f} ms ({100 * (tb - ta * k) / max(tb, 1):.1f}% of the large run)']
    for title, ma, mb in (('inclusive', ia, ib), ('self (port/std folded into the kin caller)', sa, sb)):
        o.append(f'\n-- top {top} kin functions by {title} time beyond linear (ms; ms per 1,000 units at N and at {k:g}N)')
        o.append(f'  {"excess ms":>10} {"share":>6} {"/1k@N":>8} {"/1k@xN":>8} {"x":>6}  function (module)')
        info = dict(infa, **infb)
        ex = sorted(((mb[n] - ma.get(n, 0) * k, n) for n in mb if info.get(n, ('', False))[1] or title.startswith('self')),
                    reverse=True)[:top]
        for e, n in ex:
            pa, pb = 1000 * ma.get(n, 0) / ua, 1000 * mb[n] / ub
            o.append(f'  {e:10.0f} {100 * mb[n] / tb:5.1f}% {pa:8.2f} {pb:8.2f} {pb / pa if pa else float("inf"):6.1f}  '
                     f'{n[:48]} ({info[n][0]})')
    return '\n'.join(o)


def cmd_growth(a):
    print(growth(a.a, a.b, a.units_a, a.units_b, a.top))


def cmd_profile(a):
    work = Path(a.work).resolve()
    _, unit, n0, settings, klimits = gen.KINDS[a.kind]
    n0 = a.n or n0
    folded = []
    for n in (n0, n0 * a.mult):
        inp = work / 'inputs' / f'{a.kind}-{n}.html'
        inp.parent.mkdir(exist_ok=True)
        if not inp.exists():
            inp.write_text(gen.generate(a.kind, n))
        label = f'prof-{a.kind}-{a.host}-{n}'
        cmd = [sys.executable, str(HERE / 'profile.py'), 'run', '--work', str(work), '--host', a.host,
               '--input', str(inp), '--label', label, '--top', '15']
        for k, v in settings.items():
            cmd += ['--setting', f'{k}={v}']
        for k, v in dict(klimits, **dict(kv.split('=') for kv in a.limit)).items():
            cmd += ['--limit', f'{k}={v}']
        if a.profiler:
            cmd += ['--profiler', a.profiler]
        subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL)
        folded.append(work / (label + '.folded'))
    text = growth(str(folded[0]), str(folded[1]), n0, n0 * a.mult, a.top)
    (work / f'growth-{a.kind}-{a.host}.txt').write_text(text + '\n')
    print(text)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest='cmd', required=True)
    b = sub.add_parser('build')
    b.add_argument('--work', required=True)
    b.add_argument('--hosts', default='rust,go')
    r = sub.add_parser('run')
    r.add_argument('--work', required=True)
    r.add_argument('--out', required=True)
    r.add_argument('--kinds')
    r.add_argument('--hosts', default='rust,go')
    r.add_argument('--steps', type=int, default=4)
    r.add_argument('--n', action='append', default=[], help='KIND=N, the first size')
    r.add_argument('--cap-mb', type=float, default=5000)
    r.add_argument('--timeout', type=float, default=900)
    r.add_argument('--jobs', type=int, default=2)
    p = sub.add_parser('report')
    p.add_argument('results')
    p.add_argument('--md', action='store_true')
    g = sub.add_parser('growth')
    g.add_argument('a')
    g.add_argument('b')
    g.add_argument('--units-a', type=float, required=True)
    g.add_argument('--units-b', type=float, required=True)
    g.add_argument('--top', type=int, default=25)
    f = sub.add_parser('profile')
    f.add_argument('--work', required=True)
    f.add_argument('--kind', required=True, choices=sorted(gen.KINDS))
    f.add_argument('--host', default='rust', choices=['rust', 'go'])
    f.add_argument('--n', type=int)
    f.add_argument('--mult', type=int, default=8)
    f.add_argument('--limit', action='append', default=[], help='NAME=N')
    f.add_argument('--profiler', choices=['xctrace', 'sample'])
    f.add_argument('--top', type=int, default=25)
    a = ap.parse_args()
    {'build': cmd_build, 'run': cmd_run, 'report': cmd_report, 'growth': cmd_growth, 'profile': cmd_profile}[a.cmd](a)


if __name__ == '__main__':
    main()
