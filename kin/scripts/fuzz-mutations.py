#!/usr/bin/env python3
"""D1202-D1204 C4 fix mutants; each must turn its gate RED. Sources restored byte-exactly."""
from pathlib import Path
import gzip,hashlib,json,os,shutil,subprocess,sys
repo=Path(__file__).resolve().parents[2];os.chdir(repo)
out=repo/'docs/research/data/d1202/mutations';out.mkdir(parents=True,exist_ok=True)
M=[
 # fonts and parsers (D1202)
 ('admit-no-em-floor','kin/fontadmit.kin','    (if (< em 16) (return 0))\n','',['unit'],'unitsPerEm 15'),
 ('fontbytes-half-word','kin/fontbytes.kin','(if (> at (- (blob-len b) 2)) (return 0))','(if (> at (- (blob-len b) 1)) (return 0))',['unit'],'FAIL'),
 ('raw-font-unadmitted','kin/resolveplan.kin','(do (if (== (fa-admit b) 0) (return 0))','(do (if (== (fa-admit b) 2) (return 0))',['unit'],'tag without a directory'),
 ('cff-index-past-end','kin/cffsubset.kin','      (if (> (cz-index-end b at) (blob-len b)) (return 0))\n','',['unit'],'data ends past the file'),
 ('jpeg-icc-overlong','kin/jpeg.kin','(do (if (== (jg-fits b (+ at 2) (jg-u16 b (+ at 2))) 0)\n                      (return found))','(do',['unit'],'FAIL'),
 ('shape-unbounded-nesting','kin/shape.kin','  (if (>= (cells-at ops 1) (sh-max-nesting)) (return 0))\n','',['unit'],'sixty-fifth'),
 ('shape-no-visit-budget','kin/shape.kin','    (cells-set ops 4 budget))','    (cells-set ops 4 0))',['shape'],'Error while executing task'),
 ('shape-sort-unstable','kin/shape.kin','(== (sh-row-before out c a) 0)','(== (sh-row-before out c a) 1)',['shape'],'Error while executing task'),
 ('shape-base-cache-off-by-one','kin/shape.kin','        (do (cells-set ops 2 j)','        (do (cells-set ops 2 (- j 1))',['shape'],'Error while executing task'),
 # text, style and SVG complexity (D1203)
 ('base64-padding-from-end','kin/base64.kin','(do (if (== n skip) (return i))','(do (if (== n 0) (return i))',['dataurl'],'Error while executing task'),
 ('linebreak-sp-run','kin/linebreak.kin','(set sksp (lb-memo memo back 2))','(set sksp back)',['unit'],'two spaces'),
 ('linebreak-ri-run','kin/linebreak.kin','(set rirun (+ 1 (lb-memo memo back 4)))','(set rirun 1)',['linebreak'],'Error while executing task'),
 ('graphemes-skip-hint-start','kin/graphemes.kin','    (while (>= i from)','    (while (> i from)',['unit'],'counting from a boundary'),
 ('grid-growable-lost','kin/gridtrack.kin','(cells-set born i 1))','(cells-set born i 0))',['gridtrack'],'Error while executing task'),
 ('svghints-every-occurrence','kin/svghints.kin','    (if (== (cells-at pool (+ (cells-at table slot) 2)) n) (return 1))','    (return 1)',['unit'],'two distinct'),
 ('svg-overhead-free','kin/svgpaint.kin','(cells-set active 1 (+ (cells-at active 1) (+ cost (sg-instance-overhead)))))','(cells-set active 1 (+ (cells-at active 1) cost)))',['unit'],'4096 instances'),
 ('retab-pen-stuck','kin/para.kin','(cells-set pens li (+ pen (sh-advance-at buf i))))))))','(cells-set pens li pen))))))',['unit'],'FAIL'),
 ('sheet-nesting-unbounded','kin/sheet.kin','        (lk-check (lk-tree-depth) (i64 (rule-depth rules owner)))\n','',['fuzz-replay'],'fixed-case oracle'),
]
only=set(sys.argv[1:])
if only:M=[m for m in M if m[0] in only]
lock=Path('.mutation-lock');lock.mkdir()
paths=sorted({Path(m[1]) for m in M});backups={p:p.read_bytes() for p in paths}
for i,(p,b) in enumerate(backups.items()):(lock/f'source-{i}.bin').write_bytes(b)
(lock/'manifest.json').write_text(json.dumps({str(p):hashlib.sha256(b).hexdigest() for p,b in backups.items()},indent=2)+'\n')
prior=out/'mutations.json';records=[r for r in json.loads(prior.read_text()) if r['name'] not in {m[0] for m in M}] if prior.exists() else []
try:
 for name,path,before,after,gate,assertion in M:
  assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
  src=Path(path);orig=backups[src];assert orig.count(before.encode())==1,name
  src.write_bytes(orig.replace(before.encode(),after.encode()))
  subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
  log=Path('/tmp/nome-g-mut-'+name+'.txt');print('START',name,gate,flush=True)
  try:
   with log.open('wb') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT)
   text=log.read_text(errors='replace')
   compiled=not any(x in text for x in ['declared and not used','could not compile','undefined:','error CS','not in scope','syntax error','cannot find symbol'])
   red=r.returncode!=0 and assertion in text and compiled
   records.append(dict(name=name,path=path,gate=gate,exit=r.returncode,assertion=assertion,red=red,log_sha256=hashlib.sha256(log.read_bytes()).hexdigest()))
   (out/(name+'.txt.gz')).write_bytes(gzip.compress(log.read_bytes(),mtime=0))
   print(('RED ' if red else 'SURVIVED ')+name,r.returncode,flush=True)
  finally:
   src.write_bytes(orig);assert src.read_bytes()==orig
finally:
 for p,b in backups.items():p.write_bytes(b);assert p.read_bytes()==b
 for p in lock.iterdir():p.unlink()
 lock.rmdir()
 subprocess.run(['kin/scripts/emit'],check=True,stdout=subprocess.DEVNULL)
 records.sort(key=lambda r:r['name']);prior.write_text(json.dumps(records,indent=2)+'\n')
print('restored; re-emitted',flush=True)
