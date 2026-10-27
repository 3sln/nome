#!/usr/bin/env python3
"""D1180: independently compiling RED mutants with exclusive exact restore."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil,gzip,argparse
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';out=repo/'docs/research/data/d1180'
changes=[
 ('ignore-active-named-rules','kin/countercapture.kin','(== (ck-match source toks name 0) 1)','(== (ck-match source toks name 0) 99)'),
 ('drop-requested-marker-prefix','kin/counterformat.kin','(cr-effective data origin 16)','(cr-effective data 0 16)'),
 ('count-codepoints-instead-of-graphemes','kin/counterformat.kin','(return (gr-count text))','(return (cells-len text))'),
 ('leave-first-extends-cycle-member','kin/counterrules.kin','(set i start)','(set i (+ start 1))')]

parser=argparse.ArgumentParser();parser.add_argument('--only',action='append');args=parser.parse_args()
if args.only:changes=[c for c in changes if c[0] in args.only]
lock.mkdir()
original={name:Path(name).read_bytes() for _,name,*_ in changes};results=json.loads((out/'mutations.json').read_text()) if args.only and (out/'mutations.json').exists() else []
results=[r for r in results if r['source_sha256']==hashlib.sha256(Path(r['path']).read_bytes()).hexdigest()]
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=original[name].decode();assert source.count(old)==1,(label,source.count(old));Path(name).write_text(source.replace(old,new,1));log=Path('/tmp')/('nome-g-d1180-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','named counter style:','-v'],stdout=f,stderr=subprocess.STDOUT)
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
 with Path('/tmp/nome-g-d1180-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
