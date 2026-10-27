#!/usr/bin/env python3
"""D1177: independently compiling RED mutants with exclusive exact restore."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil,gzip,argparse
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';out=repo/'docs/research/data/d1177'
changes=[('drop-block-ratio', 'kin/aspectratio.kin', '(ar-through input numerator denominator)', '(ar-through input numerator (* denominator 2))'), ('drop-content-minimum', 'kin/aspectratio.kin', '(return 1)) (return 0))', '(return 0)) (return 0))'), ('ignore-auto-natural-ratio', 'kin/aspectvalue.kin', '(and (== auto 1) (and (> nw 0) (> nh 0)))', '(and (== auto 1) (and (< nw 0) (> nh 0)))'), ('drop-flex-transferred-minimum', 'kin/aspectratio.kin', '(au-content-based replaced content transfer specified)', '(au-content-based replaced content (au-none) specified)')]
changes.append(('drop-intrinsic-ratio-transfer','kin/aspectratio.kin','(return preferred)))','(return content)))'))
changes.append(('auto-ratio-loses-content-box-policy','kin/aspectvalue.kin','(if (== auto 1) (set policy 2))','(if (== auto 1) (set policy 1))'))
changes.append(('drop-wrapped-text-content-minimum','kin/aspectratio.kin','(if (> measured h) (set h measured))','(if (> measured h) (set h h))'))
parser=argparse.ArgumentParser();parser.add_argument('--only',action='append');args=parser.parse_args()
if args.only:changes=[c for c in changes if c[0] in args.only]
lock.mkdir()
original={name:Path(name).read_bytes() for _,name,*_ in changes};results=json.loads((out/'mutations.json').read_text()) if args.only and (out/'mutations.json').exists() else []
results=[r for r in results if r['source_sha256']==hashlib.sha256(Path(r['path']).read_bytes()).hexdigest()]
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=original[name].decode();assert source.count(old)==1,(label,source.count(old));Path(name).write_text(source.replace(old,new,1));log=Path('/tmp')/('nome-g-d1177-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','aspect ratio:','-v'],stdout=f,stderr=subprocess.STDOUT)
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
 with Path('/tmp/nome-g-d1177-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
