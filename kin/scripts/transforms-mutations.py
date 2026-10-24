#!/usr/bin/env python3
"""D1173 compiled assertion-RED mutants, exclusive lock and exact source restore."""
from pathlib import Path
import subprocess,json,hashlib,os,shutil,gzip,sys
repo=Path(__file__).resolve().parents[2];os.chdir(repo);lock=repo/'.mutation-lock';lock.mkdir()
out=repo/'docs/research/data/d1173'
changes=[
 ('reverse-css-list-order','kin/htmltransform.kin','(tf-then3 product step m)','(tf-then3 product m step)'),
 ('omit-reference-origin','kin/transformpaint.kin','(tf-around around matrix (+ x (cells-at origin 0)) (+ y (cells-at origin 1)))','(tf-around around matrix 0 0)'),
 ('fixed-retains-viewport','kin/transformlayout.kin','(if (== (ht-active boxes nodes t rows cb) 1)','(if (== (ht-active boxes nodes t rows cb) -1173099)'),
 ('transforms-fragment','kin/layoutbreak.kin','(cells-push out (lb-monolith boxes nodes t rows b))','(cells-push out (bk-auto))'),
 ('ignore-math-group-parentheses','kin/htmltransform.kin','(if (== kind (ct-lparen)) (return 1))','(if (== kind -1173098) (return 1))'),
 ('transforms-select-font-plans','kin/fontfeatures.kin','(< (cells-at rows (+ at 1)) (us-transform))','(< (cells-at rows (+ at 1)) (+ (us-transform) 3))'),
 ('clip-pop-cannot-close-transform','kin/dlbuild.kin','(dl-put-untransform tape) (dl-put-unclip tape))','(dl-put-unclip tape) (dl-put-unclip tape))'),
 ('emit-singular-ctm','kin/transformpaint.kin','(cells-set images (- (cells-len images) 1) 2)','(cells-set images (- (cells-len images) 1) 1)')]
selected=set(sys.argv[1:])
if selected:
 assert selected<={row[0] for row in changes},'unknown mutant'
 changes=[row for row in changes if row[0] in selected]
original={name:Path(name).read_bytes() for _,name,*_ in changes}
results=[row for row in json.loads((out/'mutations.json').read_text()) if row['name'] not in selected] if selected and (out/'mutations.json').exists() else []
try:
 for label,name,old,new in changes:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  src=original[name].decode();assert src.count(old)==1,(label,src.count(old));Path(name).write_text(src.replace(old,new,1))
  log=Path('/tmp')/('nome-g-d1173-mutant-'+label+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','engine','HTML transforms','-v'],stdout=f,stderr=subprocess.STDOUT)
   output=log.read_text();red=r.returncode!=0 and 'want "' in output and 'got  "' in output
   assert not any(t in output for t in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error']),output[-3000:]
   results.append(dict(name=label,path=name,source_sha256=hashlib.sha256(original[name]).hexdigest(),exit=r.returncode,compiled_assertion_red=red,log='mutant-'+label+'.txt.gz'))
   with gzip.open(out/('mutant-'+label+'.txt.gz'),'wb') as f:f.write(log.read_bytes())
   log.unlink();print(label,'compiled assertion RED',red,flush=True);assert red,output[-3000:]
  finally:Path(name).write_bytes(original[name])
finally:
 for name,src in original.items():Path(name).write_bytes(src)
 lock.rmdir()
 with Path('/tmp/nome-g-d1173-mutation-restore.txt').open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb','emit'],stdout=f,stderr=subprocess.STDOUT)
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 assert r.returncode==0 and all(Path(n).read_bytes()==s for n,s in original.items())
