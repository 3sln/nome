#!/usr/bin/env python3
"""D1178: independently compiling RED mutants with exclusive exact restore."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil,gzip,argparse
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';out=repo/'docs/research/data/d1178'
changes=[
 ('drop-last-line-policy','kin/para.kin','^I32 last-code (rem (quot plan 4) 8)','^I32 last-code 0'),
 ('ignore-none','kin/usedtext.kin','(if (> word 0) (return word))','(if (> word 1) (return word))'),
 ('word-instead-of-character','kin/usedtext.kin','(if (== word 4) (return 3))','(if (== word 3) (return 2)) (if (== word 4) (return 2))'),
 ('retain-optional-ligatures','kin/cssshape.kin','(if (== character-justify 1)\n    (do','(if (== character-justify 0)\n    (do'),
 ('drop-inline-opportunities','kin/textpass.kin','(if (== active 0) (return 0))','(if (>= active 0) (return 0))')]
parser=argparse.ArgumentParser();parser.add_argument('--only',action='append');args=parser.parse_args()
if args.only:changes=[c for c in changes if c[0] in args.only]
lock.mkdir()
original={name:Path(name).read_bytes() for _,name,*_ in changes};results=json.loads((out/'mutations.json').read_text()) if args.only and (out/'mutations.json').exists() else []
results=[r for r in results if r['source_sha256']==hashlib.sha256(Path(r['path']).read_bytes()).hexdigest()]
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=original[name].decode();assert source.count(old)==1,(label,source.count(old));Path(name).write_text(source.replace(old,new,1));log=Path('/tmp')/('nome-g-d1178-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','alignment:','-v'],stdout=f,stderr=subprocess.STDOUT)
   output=log.read_text();red=r.returncode!=0 and 'want "' in output and 'got  "' in output
   assert not any(t in output for t in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),output[-3000:]
   results=[row for row in results if row['name']!=label]
   results.append(dict(name=label,path=name,source_sha256=hashlib.sha256(original[name]).hexdigest(),exit=r.returncode,compiled_assertion_red=red,log='mutant-'+label+'.txt.gz'))
   with gzip.open(out/('mutant-'+label+'.txt.gz'),'wb') as f:f.write(log.read_bytes())
   print(label,'compiled assertion RED',red,flush=True);assert red,output[-3000:]
  finally:Path(name).write_bytes(original[name])
finally:
 for name,source in original.items():Path(name).write_bytes(source)
 lock.rmdir()
 with Path('/tmp/nome-g-d1178-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
