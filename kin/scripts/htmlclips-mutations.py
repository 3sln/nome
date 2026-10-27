#!/usr/bin/env python3
"""D1181: compiling assertion RED mutants, with exclusive exact restoration."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil,gzip
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';lock.mkdir();out=repo/'docs/research/data/d1181'
changes=[('lose-normalized-ellipse-fallback','kin/svgclip.kin','(sh-resource-ellipse styles values nodes attrs text el vw vh local-tolerance path)','(sh-resource-ellipse styles values nodes attrs text el vw vh 0 path)'),('drop-page-mask-lowering','kin/svgimage.kin','(if (== found 0) (return 0))','(if (>= found 0) (return 0))'),('lose-context-clip','kin/clipeffect.kin','(if (== kind 0) (return 0))','(if (>= kind 0) (return 0))'),('lose-top-inset','kin/htmlclip.kin','(hc-pair shape 5 bh)','(* 0 (hc-pair shape 5 bh))'),('lose-path-winding','kin/htmlclip.kin','(if (== (hc-is t a (+ a n) 9) 1) (set rule 1))','(if (== (hc-is t a (+ a n) 9) 1) (set rule 0))'),('drop-present-prefix-comma','kin/values.kin','(if (> (prefix-comma-count node k kids) 1)','(if (> (prefix-comma-count node k kids) 999)')]
original={name:Path(name).read_bytes() for _,name,*_ in changes};results=[]
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  source=original[name].decode();assert old in source;Path(name).write_text(source.replace(old,new,1));log=Path('/tmp')/('nome-g-d1181-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','HTML clip-path','-v'],stdout=f,stderr=subprocess.STDOUT)
   output=log.read_text();red=r.returncode!=0 and 'want "' in output and 'got  "' in output
   assert not any(t in output for t in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),output[-3000:]
   results.append(dict(name=label,path=name,source_sha256=hashlib.sha256(original[name]).hexdigest(),exit=r.returncode,compiled_assertion_red=red,log='mutant-'+label+'.txt.gz'))
   with gzip.open(out/('mutant-'+label+'.txt.gz'),'wb') as f:f.write(log.read_bytes())
   print(label,'compiled assertion RED',red,flush=True);assert red,output[-3000:]
  finally:Path(name).write_bytes(original[name]);log.unlink(missing_ok=True)
finally:
 for name,source in original.items():Path(name).write_bytes(source)
 lock.rmdir()
 log=Path('/tmp/nome-g-d1181-mutation-restore.txt')
 with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
