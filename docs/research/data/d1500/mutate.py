#!/usr/bin/env python3
"""D1500/D1501 mutants: each baked into the tree, its gate run, the tree
restored in `finally` (scratch only; the record goes to data/d1500/)."""
import os, subprocess, sys
from pathlib import Path
repo = Path('/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a78b3ea01666ccee7')
os.chdir(repo)
env = dict(os.environ, GOCACHE=str(repo / '.cache/go-build'))
lock = repo / '.mutation-lock'
out = Path(sys.argv[1])

UNIT = ['kin/scripts/cap', '900', 'kin/scripts/unit', 'go']
CTX = ['kin/scripts/cap', '900', 'kin/scripts/go-context', 'TestFactsJobs']

mutants = [
    ('D1500: the kept footer is not compared with the key (a footer rewritten in place is kept)', 'kin/substitute.kin',
     '''        (do (if (!= (cells-at key (+ hl (- i dense))) (cells-at rows i)) (return 0))''',
     '''        (do (if (!= (cells-at key (+ hl (- i dense))) (cells-at key (+ hl (- i dense)))) (return 0))''', UNIT),
    ('D1500: a call keeps the footer without the dense rows being complete (a DOM that grew)', 'kin/substitute.kin',
     '''    (if (!= dense (* (* (node-count nodes) (ut-slot-count)) 3)) (return 0))
    (let [^I32 hl''',
     '''    (let [^I32 hl''', UNIT),
    ('D1500: the key leaves out the lengths of the arenas the footer reads (only the footer is compared)', 'kin/substitute.kin',
     '''      (while (< i hl)
        (do (if (!= (cells-at key i) (cells-at head i)) (return 0))''',
     '''      (while (< i 0)
        (do (if (!= (cells-at key i) (cells-at head i)) (return 0))''', UNIT),
    ('D1501: the join does not make the listed boxes again (names interned by the jobs\' own pairs)', 'kin/layoutfill.kin',
     '''              (lo-facts-copy-row fa facts db (af-stride))
              (lo-facts-copy-row mo model db (td-model-stride))''',
     '''''', UNIT),
    ('D1501: an anonymous item\'s cells written at its box number, not its row in the unit', 'kin/layoutfill.kin',
     '''(lo-anon-item t rows (bx-at boxes up (bf-el)) (- b first)''',
     '''(lo-anon-item t rows (bx-at boxes up (bf-el)) b''', UNIT),
    ('D1501: Go appends the units\' records in reverse (TestFactsJobsGiveKinsBytes)', 'host/go/port/port.go',
     '''		FactsJob(in[0], in[1], in[2], in[3], in[4], in[5], in[6], in[7], in[8], in[9], parents, t, dims, int32(i), rec)
		outs[i] = rec.V''',
     '''		FactsJob(in[0], in[1], in[2], in[3], in[4], in[5], in[6], in[7], in[8], in[9], parents, t, dims, int32(i), rec)
		outs[n-1-i] = rec.V''', CTX),
]

lock.mkdir()
try:
    with out.open('w') as log:
        for k, (name, path, old, new, gate) in enumerate(mutants):
            p = repo / path
            src = p.read_text()
            assert src.count(old) == 1, (name, src.count(old))
            try:
                p.write_text(src.replace(old, new))
                if path.endswith('.kin'):
                    subprocess.run(['kin/scripts/emit'], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                r = subprocess.run(gate, env=env, capture_output=True, text=True)
                said = r.stdout + r.stderr
                red = r.returncode != 0 or 'FAIL' in said
                lines = [l for l in said.splitlines() if 'FAIL' in l or 'want' in l or 'got' in l or 'DATA RACE' in l or 'assert' in l][:6]
                log.write('%s %d: %s (%s)\n' % ('RED' if red else 'SURVIVED', k, name, ' '.join(gate[3:])))
                for l in lines:
                    log.write('    ' + l.strip()[:200] + '\n')
                log.flush()
            finally:
                p.write_text(src)
    subprocess.run(['kin/scripts/emit'], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
finally:
    lock.rmdir()
print('done')
