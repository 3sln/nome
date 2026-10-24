#!/usr/bin/env python3
"""D1169 compiled assertion-RED mutations, exclusive lock and byte-exact restoration."""
from pathlib import Path
import hashlib,json,os,shutil,subprocess,time
root=Path(__file__).resolve().parents[2];os.chdir(root)
mutants=[
 ('inline-advances','kin/para.kin','(sh-set-advance buf i w)))))','(sh-set-advance buf i 0)))))',['engine','inlinebox','-v'],'inlinebox: padding and border reserve inline start'),
 ('clone-continuation','kin/lines.kin','(return (cells-at lx (+ (+ (* n 2) 4) from)))','(return 0)',['unit','go'],'--- FAIL: TestCloneDebtsReserveContinuationStartsBeforeBreaking'),
 ('slice-strip','kin/fragment.kin','(cells-set frags (+ (* frag (fr-stride)) (ff-strip-size)) size)','(cells-set frags (+ (* frag (fr-stride)) (ff-strip-size)) 0)',['unit','go'],'--- FAIL: TestOnlyAcceptedInlineLinesGetPaintFragments'),
 ('inline-baseline-alias','kin/inlinerect.kin','(if (== (cells-at up current) box)','(if (== current -1169008)',['unit','go'],'--- FAIL: TestInlineFontBaselineFollowsTextAliasesAndNestedAncestorRows'),
 ('inline-paint-boundary','kin/paint.kin','(if (or (== (pa-positioned boxes i) 1) (== (pa-makes-context boxes i) 1))\n      (return -1))','(if (== i -1169009)\n      (return -1))',['unit','go'],'--- FAIL: TestInlineStackingUnitOwnsItsDescendantsOnce'),
]
lock=root/'.mutation-lock';lock.mkdir();backups={p:Path(p).read_bytes() for _,p,*_ in mutants};results=[]
env=dict(os.environ,LC_ALL='en_US.UTF-8',LC_CTYPE='en_US.UTF-8',LANG='en_US.UTF-8')
try:
 for name,path,before,after,gate,needle in mutants:
  if shutil.disk_usage(root).free<10*1024**3:raise RuntimeError('STOP below 10 GiB')
  original=backups[path];source=original.decode();assert source.count(before)==1,(name,source.count(before));Path(path).write_text(source.replace(before,after));start=time.monotonic()
  log=Path('/tmp/nome-g-d1169-mutation-'+name+'.txt')
  try:
   with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900','bb',*gate],stdout=f,stderr=subprocess.STDOUT,env=env)
   text=log.read_text();assert r.returncode!=0 and needle in text,(name,r.returncode,text[-4500:])
   assert not any(x in text for x in ['could not compile','undefined:','error CS','syntax error','----- Error','panic:','panicked at']),name+' failed before assertions'
   results.append(dict(name=name,path=path,gate=gate,exit=r.returncode,seconds=time.monotonic()-start,compiled_assertion_red=True,source_sha256=hashlib.sha256(original).hexdigest(),tail=text[-4000:]))
   print(name,'compiled assertion RED',flush=True)
  finally:
   Path(path).write_bytes(original);assert Path(path).read_bytes()==original
finally:
 for path,data in backups.items():Path(path).write_bytes(data)
 lock.rmdir()
 with Path('/tmp/nome-g-d1169-mutant-restored-emit.txt').open('w') as f:subprocess.run(['kin/scripts/cap','900','bb','emit'],check=True,stdout=f,stderr=subprocess.STDOUT,env=env)
 Path('docs/research/data/d1169/mutations.json').write_text(json.dumps(results,indent=2)+'\n')
assert len(results)==len(mutants)
