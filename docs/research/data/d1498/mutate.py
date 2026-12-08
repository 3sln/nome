import sys
path, name = sys.argv[1], sys.argv[2]
s = open(path).read()
M = {
    # skip a unit: a worker claims two indices and runs one
    "skip": ("let i = NEXT.fetch_add(1, SeqCst);\n        if i >= n { return; }",
             "let i = NEXT.fetch_add(if WORKER.with(|w| w.get()) { 2 } else { 1 }, SeqCst);\n        if i >= n { return; }"),
    # run twice: a worker runs its unit again
    "twice": ("        job(i);\n        UNIT.with(|u| u.set(None));",
              "        job(i);\n        if WORKER.with(|w| w.get()) && i % 7 == 3 { job(i); }\n        UNIT.with(|u| u.set(None));"),
    # wrong failure order: the highest-index failure raised
    "order": (".iter().min_by_key(|(i, _)| *i)", ".iter().max_by_key(|(i, _)| *i)"),
    # first recorded failure wins (the order failures happened in)
    "first": (".iter().min_by_key(|(i, _)| *i)", ".iter().next()"),
    # the leader returns before the workers have finished
    "early": ("while STOPPED.load(SeqCst) == 0 && (DONE.load(SeqCst) < n || s.inside > 0) {",
              "while STOPPED.load(SeqCst) == 0 && (DONE.load(SeqCst) + 1 < n) {"),
    # a worker runs its unit without the calling engine's installs (port.rs)
    "noseed": ("let _restore = Unseed(Some(seed.swap_in()), install_executor(None));",
               "let _restore = Unseed(None, install_executor(None));"),
}
a, b = M[name]
assert s.count(a) == 1, (name, s.count(a))
open(path, "w").write(s.replace(a, b))
print("mutant", name)
