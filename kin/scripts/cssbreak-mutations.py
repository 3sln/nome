#!/usr/bin/env python3
"""D1170 CSS text compiled assertion-RED mutations, exclusive lock and byte-exact restoration."""
from pathlib import Path
import hashlib,json,os,shutil,subprocess,time
root=Path(__file__).resolve().parents[2];os.chdir(root)
mutants=[
 ('nowrap-opportunities','kin/cssbreak.kin','(if (== (ws-wraps wrap-ws) 0) (return 0))','(if (== ws -1170099) (return 0))',['engine','CSS break controls','-v'],'CSS break controls: nowrap'),
 ('preserved-space-width','kin/lines.kin','(!= ws (ws-break-spaces))','(== ws (ws-break-spaces))',['unit','go'],'--- FAIL: TestProductionPreservedSpaceMinima'),
 ('break-word-minimum','kin/lines.kin','(!= (cells-at lx (- (cells-len lx) 2)) 1)','(!= (cells-at lx (- (cells-len lx) 2)) -1170099)',['unit','go'],'--- FAIL: TestProductionOverflowWrapIntrinsicDistinction'),
 ('boundary-ancestor','kin/cssbreak.kin','(if (== left right) (return left))','(if (== left right) (return fallback))',['unit','go'],'--- FAIL: TestNearestCommonAncestorIsNotAlwaysTheParagraph'),
 ('nowrap-hyphenation','kin/cssbreak.kin','(set overflow (+ overflow (ln-css-no-wrap)))','(set overflow 0)',['engine','CSS break controls','-v'],'CSS break controls: nowrap rejects auto hyphens'),
 ('default-guard-ancestors','kin/cssbreak.kin','(if (!= (ut-white-space t rows at) 0) (return 1))','(if (!= (ut-white-space t rows at) -1170099) (return 0))',['unit','go'],'--- FAIL: TestDefaultGuardRetainsIntermediateNowrapAncestors'),
 ('visible-end-rebuild','kin/lines.kin','(cells-drop out (* count 3))','(cells-drop out (cells-len out))',['unit','go'],'--- FAIL: TestPreservedVisibleEndsRebuildAfterFragmentExpansion'),
 ('other-separator-source','kin/lines.kin','(and (== (ws-collapses ws) 1) (or (== cp 32) (== cp 9)))','(and (== (ws-collapses ws) 1) (or (== cp 32) (or (== cp 9) (== cp 5760))))',['unit','go'],'--- FAIL: TestNormalOtherSeparatorsRetainTheirSourceGlyph'),
 ('negative-width-footer', 'kin/lines.kin', '(defn ^:pub ^I32 ln-line-count [^Cells out]\n  (let [^I32 total (cells-len out)]\n', '(defn ^:pub ^I32 ln-line-count [^Cells out]\n  (let [^I32 total (cells-len out)]\n    (if (> total 1) (if (== (cells-at out (- total 1)) -1170002) (return (cells-at out (- total 2)))))\n', ['unit', 'go'], '--- FAIL: TestLineWidthsCannotBeFooterDiscriminants'),
 ('tailoring-handoff','kin/cssbreak.kin','(set tailor (lb-tailor strict wb cjk))','(set tailor (+ (* 0 strict) (+ (* 0 wb) (* 0 cjk))))',['engine','CSS break CJK','-v'],'CSS break CJK: loose'),
]
lock=root/'.mutation-lock';lock.mkdir();backups={p:Path(p).read_bytes() for _,p,*_ in mutants};results=[]
env=dict(os.environ,LC_ALL='en_US.UTF-8',LC_CTYPE='en_US.UTF-8',LANG='en_US.UTF-8')
try:
 for name,path,before,after,gate,needle in mutants:
  if shutil.disk_usage(root).free<10*1024**3:raise RuntimeError('STOP below 10 GiB')
  original=backups[path];source=original.decode();assert source.count(before)==1,(name,source.count(before));Path(path).write_text(source.replace(before,after));start=time.monotonic()
  log=Path('/tmp/nome-g-d1170-mutation-'+name+'.txt')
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
 with Path('/tmp/nome-g-d1170-mutant-restored-emit.txt').open('w') as f:subprocess.run(['kin/scripts/cap','900','bb','emit'],check=True,stdout=f,stderr=subprocess.STDOUT,env=env)
 Path('docs/research/data/d1170/mutations.json').write_text(json.dumps(results,indent=2)+'\n')
assert len(results)==len(mutants)
