#!/usr/bin/env python3
"""Three C3 controls must reject a compiled but invalid experiment."""
from pathlib import Path
import gzip, hashlib, json, shutil, subprocess
repo=Path(__file__).resolve().parents[2]
out=repo/'docs/research/data/d1201';out.mkdir(parents=True,exist_ok=True)
mutants=[
 ('wrong-page-sweep','kin/scripts/benchbook.py',b"pages = int(sys.argv[2])",b"pages = int(sys.argv[2]) + 1",'PDF page count'),
 ('retain-disabled','kin/scripts/arena-bench',b'os.Getenv("NOME_ARENA_RETAIN")=="1"',b'os.Getenv("NOME_ARENA_RETAIN")=="never"','lifetime control inactive'),
 ('missing-allocation-counter','kin/scripts/arena-bench',b'arenaGrowth++ }; c.V = append(c.V, v)',b'arenaGrowth+=0 }; c.V = append(c.V, v)','missing allocation measurements')]
lock=repo/'.mutation-lock';lock.mkdir()
originals={repo/m[1]:(repo/m[1]).read_bytes() for m in mutants}
for i,(p,b) in enumerate(originals.items()):(lock/str(i)).write_bytes(b)
records=[]
try:
 for name,path,before,after,expected in mutants:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=repo/path;original=originals[source];assert original.count(before)==1
  try:
   source.write_bytes(original.replace(before,after));print('START '+name,flush=True)
   log=Path('/tmp/nome-g-'+name+'.txt')
   with log.open('wb') as f:r=subprocess.run(['kin/scripts/cap','900','bb','arena-check'],cwd=repo,stdout=f,stderr=subprocess.STDOUT)
   raw=log.read_bytes();assert r.returncode!=0 and expected.encode() in raw,(name,r.returncode,raw[-3000:])
   assert not any(s in raw for s in (b'could not compile',b'undefined:',b'error CS',b'syntax error'))
   (out/(name+'.txt.gz')).write_bytes(gzip.compress(raw,mtime=0))
   records.append(dict(name=name,gate='arena-check',exit=r.returncode,assertion=expected,source_sha256=hashlib.sha256(original).hexdigest(),assertion_red=True))
   print('ASSERTION RED '+name,flush=True)
  finally:source.write_bytes(original);assert source.read_bytes()==original
finally:
 for p,b in originals.items():p.write_bytes(b);assert p.read_bytes()==b
 shutil.rmtree(lock)
 subprocess.run(['kin/scripts/emit'],cwd=repo,check=True,stdout=subprocess.DEVNULL)
(out/'mutations.json').write_text(json.dumps(records,indent=2)+'\n')
