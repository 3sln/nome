#!/usr/bin/env python3
"""The eager windows' generative differential (D1948): `bb eagerwin --fuzz`.

    kin/scripts/eagerwin --fuzz                      the gate's fixed seeds
    kin/scripts/eagerwin --fuzz --seeds N --from S   seeds S .. S+N-1 (a hunt)
    kin/scripts/eagerwin --fuzz --list S,T,...       those seeds
        [--shard K/N]       the run's K-th seed of every N (remote-gates' jobs)
        [--jobs J]          documents rendered at once (default 2; a GitHub
                            runner takes its core count)
        [--no-minimize]     report a failure's seed without cutting it down
        [--budget SECONDS]  the run's time, minimizing included, past which
                            a failure is left unminimized (default 1500)
        [--keep DIR]        keep every failing document (and its minimized
                            repro) in DIR
        [--with f,g]        a hunt's seeds whose drawn features include one
                            of these (fuzzdoc's names), the rest skipped: a
                            hunt focused on them (D1954: footnotes)

kin/scripts/eagerwin builds the two arms and runs this with `--go`, `--rust`,
`--work` and `--root`. For every seed, kin/scripts/fuzzdoc.py writes a
document, and each arm renders it whole and windowed (Go: ewslice.go's
fuzzMain; Rust: ewloop.rs): EW5's loop at 1- and 2-page windows and `Render`
at `eager-window-pages` 0, the production route (64-page windows, or EW2's
byte route where its screen takes the bytes). THE RULE: every windowed
render is the whole render's bytes or a decline (no windows), the two arms
write the same windows, and neither errs. Any other outcome prints `FAIL`,
the seed and its features, and -- unless `--no-minimize` -- a minimized
repro: a delta-debugging pass over the features the seed switched on
(fuzzdoc's per-feature streams keep every other feature as it was), then
the unit count halved while it still fails, each step re-rendered on the arm
that failed. The repro is a fuzzdoc command line.

KNOWN CAUSES (kin/scripts/fuzz-known.txt): a seed of the fixed set listed
there with its ROADMAP parking-lot reason is reported as `known`, not
`FAIL`; a listed seed that passes is printed so the list stays short. Its
`repro` rows are the recorded causes' minimized documents (the committed
fixtures): the fixed run renders each after its seeds and says whether it
still fails, neither outcome failing the gate. Its `fixed` rows (D1956) are
the fixed causes' minimized documents, which the fixed run requires to pass.
"""
import concurrent.futures
import os
import subprocess
import sys
import threading
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import fuzzdoc  # noqa: E402

# THE GATE'S FIXED SEEDS: sized to run in about ten minutes on this machine
# at two jobs (plan note §32.1; 60 seeds took 206 s, 90 more 453 s). A hunt
# names its own range.
GATE_FROM, GATE_SEEDS = 1, 150


class Case:
    def __init__(self, seed, units=None, only=None):
        self.seed = seed
        self.units = units
        self.only = only

    def name(self):
        s = "fuzz/%d" % self.seed
        if self.units is not None:
            s += "-u%d" % self.units
        if self.only is not None:
            s += "-f%d" % len(self.only)
        return s

    def argv(self):
        a = [str(self.seed)]
        if self.units is not None:
            a += ["--units", str(self.units)]
        if self.only is not None:
            a += ["--only", ",".join(self.only) or ","]
        return a

    def command(self):
        return "python3 kin/scripts/fuzzdoc.py " + " ".join(self.argv())


def write(case, work):
    d, on = fuzzdoc.build(case.seed, case.units, case.only)
    path = os.path.join(work, case.name().replace("/", "_") + ".html")
    with open(path, "w") as fh:
        fh.write(fuzzdoc.render(d))
    return path, d, on


def run_go(opts, items):
    """items: [(name, path)]. Answers {name: (w1, w2, eq1, eq2, routed, err)}."""
    lst = os.path.join(opts.work, "go-%d-%d-%d.tsv" % (os.getpid(), threading.get_ident(), time.monotonic_ns()))
    with open(lst, "w") as fh:
        for name, path in items:
            fh.write("%s\t%s\t%s\n" % (name, path, opts.root))
    p = subprocess.run([opts.go, "--fuzz", lst], capture_output=True, text=True)
    out = {}
    for line in p.stdout.splitlines():
        f = line.split("\t")
        if len(f) >= 10 and f[0] == "fuzz":
            out[f[1]] = (int(f[2]), int(f[3]), f[4] == "true", f[5] == "true", f[6] == "true",
                         f[10] if len(f) > 10 else "", f[7], f[8] == "true", f[9] == "true")
    for name, _ in items:
        if name not in out:
            out[name] = (0, 0, True, True, True, "go arm died: rc %d %s" % (p.returncode, p.stderr[-400:]), "?", False, True)
    os.unlink(lst)
    return out


def run_rust(opts, items, go):
    """items: [(name, path)], go: run_go's answers (the windows Rust must
    write). Answers {name: (w1, w2, eq1, eq2, routed, err)}."""
    lst = os.path.join(opts.work, "rs-%d-%d-%d.tsv" % (os.getpid(), threading.get_ident(), time.monotonic_ns()))
    with open(lst, "w") as fh:
        for name, path in items:
            g = go.get(name, (-1, -1))
            fh.write("%s\t%s\t%s\t1\t%d\t%d\n" % (name, path, opts.root, g[0], g[1]))
    p = subprocess.run([opts.rust, lst], capture_output=True, text=True)
    out = {}
    for line in p.stdout.splitlines():
        f = line.split("\t")
        if len(f) >= 7 and f[0] == "loop-rust":
            kv = dict(x.split("=", 1) for x in f[2:7] if "=" in x)
            eq = kv.get("equal", "true,true").split(",")
            out[f[1]] = (int(kv.get("windows1", "0")), int(kv.get("windows2", "0")), eq[0] == "true",
                         eq[1] == "true", kv.get("routed") == "true", f[7] if len(f) > 7 else "")
    for name, _ in items:
        if name not in out:
            out[name] = (0, 0, True, True, True, "rust arm died: rc %d %s" % (p.returncode, p.stderr[-400:]))
    os.unlink(lst)
    return out


def whole_error(x):
    """The whole render itself failed (a limit, a crash): no differential to
    judge. Counted and listed, never a windowing failure."""
    return x is not None and x[5].startswith(("render:", "render: "))


def failures(g, r):
    """The checks one document fails: a set of kinds, `go:loop1` and so on."""
    bad = set()
    for arm, x in (("go", g), ("rust", r)):
        if x is None or whole_error(x):
            continue
        if x[5]:
            bad.add(arm + ":error")
            continue
        for k in (0, 1):
            if x[k] > 0 and not x[2 + k]:
                bad.add("%s:loop%d" % (arm, k + 1))
        if not x[4]:
            bad.add(arm + ":routed")
    if g is not None and r is not None and not g[5] and not r[5]:
        for k in (0, 1):
            if g[k] != r[k]:
                bad.add("windows%d" % (k + 1))
    return bad


def check(opts, case, arms):
    """Render one case on the named arms; its failure kinds."""
    path, _, _ = write(case, opts.work)
    name = case.name()
    g = run_go(opts, [(name, path)])[name] if "go" in arms else None
    r = run_rust(opts, [(name, path)], {name: g} if g else {})[name] if "rust" in arms else None
    os.unlink(path)
    return failures(g, r)


def minimize(opts, seed, kind, deadline=None):
    """Delta debugging (ddmin) over the seed's features, then the units
    halved, while `kind` still fails, until `deadline` (then the smallest
    so far). Answers the smallest case found and the probes it took."""
    arms = {"go"} if kind.startswith("go:") else {"rust"} if kind.startswith("rust:") else {"go", "rust"}
    _, on = fuzzdoc.build(seed)
    d0, _ = fuzzdoc.build(seed)
    units = d0.n
    probes = [0]

    def fails(only, u):
        if deadline is not None and time.time() > deadline:
            return False
        probes[0] += 1
        return kind in check(opts, Case(seed, u, only), arms)

    cur = list(on)
    n = 2
    while len(cur) >= 2:
        chunk = max(1, len(cur) // n)
        parts = [cur[i:i + chunk] for i in range(0, len(cur), chunk)]
        reduced = False
        for k, part in enumerate(parts):
            rest = [x for j, p in enumerate(parts) if j != k for x in p]
            if fails(rest, units):
                cur, n, reduced = rest, max(n - 1, 2), True
                break
        if not reduced:
            if n >= len(cur):
                break
            n = min(len(cur), n * 2)
    if len(cur) == 1 and fails([], units):
        cur = []
    while units > 8 and fails(cur, units // 2):
        units //= 2
    # Then the units by eighths: the smallest prefix past the last halving.
    step = max(1, units // 8)
    while units - step > 8 and fails(cur, units - step):
        units -= step
    return Case(seed, units, cur), probes[0]


def load_known():
    """fuzz-known.txt: `SEED<TAB>reason` rows (a seed of the fixed set),
    `repro<TAB>SEED [--units N] [--only f,g]<TAB>reason` rows (a minimized
    repro, the committed fixture of a recorded cause) and, D1956,
    `fixed<TAB>SEED [--units N] [--only f,g]<TAB>reason` rows (a fixed cause's
    minimized repro, which the fixed run requires to pass: a regression
    fixture)."""
    known, repros, fixed = {}, [], []
    p = os.path.join(HERE, "fuzz-known.txt")
    if not os.path.exists(p):
        return known, repros, fixed
    for line in open(p):
        line = line.rstrip("\n")
        if not line or line.startswith("#"):
            continue
        f = line.split("\t")
        if f[0] == "repro":
            repros.append((parse_case(f[1]), f[2]))
        elif f[0] == "fixed":
            fixed.append((parse_case(f[1]), f[2]))
        else:
            known[int(f[0])] = f[1]
    return known, repros, fixed


def parse_case(args):
    a = args.split()
    units, only = None, None
    if "--units" in a:
        units = int(a[a.index("--units") + 1])
    if "--only" in a:
        only = [x for x in a[a.index("--only") + 1].split(",") if x]
    return Case(int(a[0]), units, only)


class Opts:
    pass


def main(argv):
    o = Opts()
    o.go = o.rust = o.work = o.root = o.keep = None
    o.seeds, o.start, o.jobs, o.minimize, o.budget = GATE_SEEDS, GATE_FROM, 2, True, 1500
    hunt = False
    o.listed = None
    o.shard = None
    o.with_ = None
    argv = [a for a in argv if a != ""]
    i = 0
    while i < len(argv):
        a = argv[i]
        if a in ("--go", "--rust", "--work", "--root", "--keep"):
            setattr(o, a[2:], argv[i + 1])
            i += 2
        elif a == "--seeds":
            o.seeds = int(argv[i + 1]); hunt = True; i += 2
        elif a == "--from":
            o.start = int(argv[i + 1]); hunt = True; i += 2
        elif a == "--list":
            o.listed = [int(x) for x in argv[i + 1].split(",") if x]; hunt = True; i += 2
        elif a == "--jobs":
            o.jobs = int(argv[i + 1]); i += 2
        elif a == "--shard":
            k, n = argv[i + 1].split("/")
            o.shard = (int(k), int(n)); i += 2
        elif a == "--budget":
            o.budget = int(argv[i + 1]); i += 2
        elif a == "--with":
            o.with_ = [x for x in argv[i + 1].split(",") if x]; hunt = True; i += 2
            for x in o.with_:
                if x not in fuzzdoc.NAMES:
                    print("  FAIL ewfuzz: unknown feature %s" % x)
                    return 2
        elif a == "--no-minimize":
            o.minimize = False; i += 1
        else:
            print("  FAIL ewfuzz: unknown argument %s" % a)
            return 2
    if os.environ.get("GITHUB_ACTIONS") == "true" and "--jobs" not in argv:
        o.jobs = os.cpu_count() or 2
    os.makedirs(o.work, exist_ok=True)
    if o.keep:
        os.makedirs(o.keep, exist_ok=True)
    known, repros, fixed = ({}, [], []) if hunt else load_known()
    seeds = o.listed or list(range(o.start, o.start + o.seeds))
    if o.with_:
        seeds = [x for x in seeds if set(fuzzdoc.build(x)[1]) & set(o.with_)]
    if o.shard is not None:
        # One of n jobs (kin/scripts/remote-gates splits the gate so): the
        # seeds whose place in the run is k modulo n.
        seeds = [x for j, x in enumerate(seeds) if j % o.shard[1] == o.shard[0]]
    t0 = time.time()
    print("fuzz: %d seeds (%s), %d jobs" % (len(seeds), "listed" if o.listed else "%d .. %d" % (seeds[0], seeds[-1]),
                                          o.jobs), flush=True)

    def one(seed):
        c = seed if isinstance(seed, Case) else Case(seed)
        seed = c.seed
        path, d, on = write(c, o.work)
        g = run_go(o, [(c.name(), path)])[c.name()]
        r = run_rust(o, [(c.name(), path)], {c.name(): g})[c.name()]
        if o.keep and failures(g, r):
            os.replace(path, os.path.join(o.keep, os.path.basename(path)))
        else:
            os.unlink(path)
        return seed, d, on, g, r

    rows = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=o.jobs) as ex:
        for seed, d, on, g, r in ex.map(one, seeds):
            bad = failures(g, r)
            rows.append((seed, d, on, g, r, bad))
            print("fuzz\t%d\tshape=%s\tunits=%d\tgo=%d/%d\trust=%d/%d\treasons=%s\tew2=%s\tflows=%s\tbad=%s\tfeatures=%s%s"
                  % (seed, d.shape, d.n, g[0], g[1], r[0], r[1], g[6], "yes" if g[7] else "no", "equal" if g[8] else "differ",
                     ",".join(sorted(bad)) or "-", ",".join(on),
                     "\t" + (g[5] or r[5]) if (g[5] or r[5]) else ""), flush=True)
    bad_n, known_n = 0, 0
    print()
    failed = []
    for seed, d, on, g, r, bad in rows:
        if not bad:
            if seed in known:
                print("  known seed %d passes now (fuzz-known.txt: %s): take it off the list" % (seed, known[seed]))
            continue
        if seed in known:
            known_n += 1
            print("  known seed %d: %s (%s)" % (seed, ",".join(sorted(bad)), known[seed]))
            continue
        bad_n += 1
        failed.append((seed, sorted(bad)[0]))
        print("FAIL seed %d: %s%s -- %s" % (seed, ",".join(sorted(bad)),
                                           "" if g[8] else " (the two flows differ: D1917's class)",
                                           Case(seed).command()), flush=True)
    # THE MINIMIZER, a failure a job, within a budget (a hunt's job must end
    # inside GitHub's limit): a failure past it is reported unminimized.
    if o.minimize and failed:
        deadline = t0 + o.budget

        def shrink(x):
            seed, kind = x
            if time.time() > deadline:
                return seed, kind, None, 0
            m, probes = minimize(o, seed, kind, deadline)
            return seed, kind, m, probes
        print()
        with concurrent.futures.ThreadPoolExecutor(max_workers=o.jobs) as ex:
            for seed, kind, m, probes in ex.map(shrink, failed):
                if m is None:
                    print("  seed %d not minimized (the budget, %ds, is spent)" % (seed, o.budget), flush=True)
                    continue
                _, mon = fuzzdoc.build(m.seed, m.units, m.only)
                print("  minimized seed %d (%s, %d probes): %s   [%s, %d units]"
                      % (seed, kind, probes, m.command(), ",".join(mon) or "no feature", m.units), flush=True)
                if o.keep:
                    path, _, _ = write(m, o.keep)
                    print("  kept %s" % path)
    # THE KNOWN REPROS (the fixed run only): each recorded cause's minimized
    # document, rendered so a fix shows -- one that passes is printed, to
    # come off the list; neither outcome fails the gate.
    if repros:
        print()
        with concurrent.futures.ThreadPoolExecutor(max_workers=o.jobs) as ex:
            for (c, why), (_, _, _, g, r) in zip(repros, ex.map(one, [c for c, _ in repros])):
                bad = failures(g, r)
                if bad:
                    print("  known repro (%s): %s -- %s" % (why, ",".join(sorted(bad)), c.command()), flush=True)
                else:
                    print("  known repro passes now (%s): take it off the list -- %s" % (why, c.command()), flush=True)
    # THE FIXED CAUSES' REPROS (D1956, the fixed run only): each must pass
    # the rule, so a fix that regresses fails the gate.
    if fixed:
        print()
        with concurrent.futures.ThreadPoolExecutor(max_workers=o.jobs) as ex:
            for (c, why), (_, _, _, g, r) in zip(fixed, ex.map(one, [c for c, _ in fixed])):
                bad = failures(g, r)
                # D1960: a fixed cause's document renders whole -- a whole
                # render at a limit (1118, the rounds limit) is no pass here.
                for arm, x in (("go", g), ("rust", r)):
                    if whole_error(x):
                        bad.add(arm + ":whole")
                if bad:
                    bad_n += 1
                    print("FAIL fixed repro (%s): %s -- %s" % (why, ",".join(sorted(bad)), c.command()), flush=True)
                else:
                    print("  fixed repro passes (%s) -- %s" % (why, c.command()), flush=True)
    windowed = sum(1 for x in rows if x[3][0] > 0 or x[3][1] > 0)
    wholes = [x for x in rows if whole_error(x[3]) or whole_error(x[4])]
    for x in wholes:
        print("  whole render failed, seed %d (not judged): %s" % (x[0], (x[3][5] or x[4][5])[:200]))
    ew2 = sum(1 for x in rows if x[3][7])
    print()
    print("summary: seeds %d, windowed (Go, 1- or 2-page) %d, declined %d, EW2 bytes %d, whole render failed %d,"
          " failures %d, known %d, %.0fs"
          % (len(rows), windowed, len(rows) - windowed, ew2, len(wholes), bad_n, known_n, time.time() - t0))
    by_shape = {}
    for x in rows:
        s = by_shape.setdefault(x[1].shape, [0, 0])
        s[0] += 1
        s[1] += 1 if (x[3][0] > 0 or x[3][1] > 0) else 0
    print("  by shape (seeds, windowed): " + ", ".join("%s %d/%d" % (k, v[0], v[1]) for k, v in sorted(by_shape.items())))
    return 1 if bad_n else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
