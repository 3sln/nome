#!/usr/bin/env python3
"""D1188 correctness guards must fail compiling assertions when disabled."""
from pathlib import Path
import argparse
import gzip
import hashlib
import json
import os
import shutil
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--output',type=Path,required=True)
args = parser.parse_args()
args.output.mkdir(parents=True,exist_ok=True)
destination_guard = '''(if (or (> (bytes-len out) 0) (or (> (cells-len rules) 0) (or (> (cells-len decls) 0)
         (or (> (cells-len sels) 0) (> (cells-len toks) 0))))) (return 0))'''
mutants = [
    ('ignore-source-bytes','kin/sheetcache.kin','(set same 0)','(set same 1)'),
    ('ignore-destination-state','kin/sheetcache.kin',destination_guard,'(if (< (bytes-len out) 0) (return 0))'),
    ('ignore-function-presence','kin/cascadeloop.kin','(if (== (bytes-at text i) 40) (return 1))','(if (== (bytes-at text i) 40) (return 0))'),
]


def gate(name,command):
    assert shutil.disk_usage(Path.cwd()).free>=10*1024**3, 'STOP disk floor'
    path = args.output/(name+'.txt.gz')
    print('FOREGROUND',name,command,flush=True)
    p = subprocess.run(['kin/scripts/cap','900','bb',*command],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,
                       env=dict(os.environ,LC_ALL='en_US.UTF-8'))
    path.write_bytes(gzip.compress(p.stdout,mtime=0))
    return p.returncode,p.stdout.decode(errors='replace')


lock = Path('.mutation-lock')
lock.open('x').close()
original = {Path(m[1]):Path(m[1]).read_bytes() for m in mutants}
results = []
try:
    for name,source,old,new in mutants:
        path = Path(source)
        text = original[path].decode()
        assert text.count(old)==1, (name,'ambiguous anchor')
        try:
            path.write_text(text.replace(old,new))
            code,log = gate(name,['unit','go'])
            # bb unit limits the failure excerpt to 80 lines. A law with many
            # failed assertions can omit its final --- FAIL summary; retain
            # the actual Go assertion location and wanted/observed values.
            assert code!=0 and 'FAIL go' in log and 'assert.go:' in log and 'want ' in log and 'got ' in log, (name,'not compiling assertion RED',code,log[-3000:])
            results.append(dict(name=name,source=source,exit=code,assertion_red=True,
                                before_sha256=hashlib.sha256(original[path]).hexdigest()))
            (args.output/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
            print('ASSERTION RED',name,flush=True)
        finally:
            path.write_bytes(original[path])
finally:
    for path,data in original.items():
        path.write_bytes(data)
    lock.unlink()
for path,data in original.items():
    assert path.read_bytes()==data
with (args.output/'restored-emit.txt.gz').open('wb') as out:
    p = subprocess.run(['kin/scripts/emit'],stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    out.write(gzip.compress(p.stdout,mtime=0))
assert p.returncode==0
for name,command in [('restored-unit',['unit']),('restored-engine',['engine'])]:
    code,log = gate(name,command)
    assert code==0 and 'FAIL' not in log, (name,code,log[-3000:])
(args.output/'restoration.json').write_text(json.dumps(dict(exact_source_restoration=True,unit=True,engine=True),indent=2)+'\n')
