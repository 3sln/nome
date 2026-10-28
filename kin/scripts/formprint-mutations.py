#!/usr/bin/env python3
"""D1187 compiling assertion-RED mutants, restored before positive gates."""
from pathlib import Path
import argparse,subprocess,hashlib,json,shutil
p=argparse.ArgumentParser();p.add_argument('--output',type=Path,required=True);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
mutants=[
 ('drop-value','kin/formvalue.kin','(cells-set pgen base (pg-text))','(cells-set pgen base (pg-empty))',['engine','static forms:','-v']),
 ('first-selected','kin/formvalue.kin','(if (>= option 0) (return option))','(if (>= option 0) (return first))',['engine','static forms:','-v']),
 ('unchecked-mark','kin/formpaint.kin','(if (== (fc-checked nodes attrs text el) 1) (set checked 1))','(if (== (fc-checked nodes attrs text el) 1) (set checked 0))',['engine','static forms:','-v']),
 ('full-bar','kin/formpaint.kin','(set fraction (fp-fraction value low high))','(set fraction (fp-fraction (+ value high) low high))',['engine','static forms:','-v']),
 ('legend-in-flow','kin/formlayout.kin','(cells-set model (+ address (bm-margin-block-start)) (- ms top))','(cells-set model (+ address (bm-margin-block-start)) ms)',['engine','static forms:','-v']),
 ('date-spacing','kin/formlayout.kin','(sh-set-advance buf i (+ advance extra))','(sh-set-advance buf i advance)',['engine','static forms:','-v']),
 ('native-command-count','kin/emitloop.kin','    (return (ep-command-count tape 0))))','    (return wrote)))',['engine','static forms:','-v']),
 ('decorative-bars','kin/tagged.kin','(or (or (> (fc-type nodes attrs text el) 0) (or (== (fc-tag nodes text el 28) 1) (== (fc-tag nodes text el 29) 1)))','(or (> (fc-type nodes attrs text el) 0)',['engine','static forms:','-v']),
 ('half-fraction','kin/formpaint.kin','(* (- (i64 value) (i64 low)) (i64 65536))','(* (- (i64 value) (i64 low)) (i64 32768))',['unit','go']),
]
def disk():assert shutil.disk_usage(Path.cwd()).free>=10*1024**3,'STOP disk floor'
def gate(name,args):
 disk();path=a.output/(name+'.txt');print('foreground',name,*args,flush=True)
 with path.open('wb') as log:r=subprocess.run(['kin/scripts/cap','900','bb',*args],stdout=log,stderr=subprocess.STDOUT)
 return r.returncode,path.read_text(errors='replace')
lock=Path('.mutation-lock');lock.open('x').close();original={Path(m[1]):Path(m[1]).read_bytes() for m in mutants};results=[]
try:
 for name,source,old,new,args in mutants:
  path=Path(source);text=original[path].decode();assert text.count(old)==1,(name,'mutation anchor count')
  try:
   path.write_text(text.replace(old,new));code,log=gate('mutant-'+name,args)
   red=code!=0 and (('engine:' in log and 'want ' in log and 'got ' in log) if args[0]=='engine' else ('FAIL go' in log and '--- FAIL:' in log))
   assert red,(name,'not an assertion-RED compiling mutant',code,log[-2000:])
   results.append(dict(name=name,source=source,before_sha256=hashlib.sha256(original[path]).hexdigest(),exit=code,assertion_red=True,log_sha256=hashlib.sha256(log.encode()).hexdigest()))
   print('ASSERTION RED',name,flush=True)
  finally:path.write_bytes(original[path])
finally:
 for path,data in original.items():path.write_bytes(data)
 lock.unlink()
for path,data in original.items():assert path.read_bytes()==data
disk()
with (a.output/'restored-emit.txt').open('wb') as out:
 r=subprocess.run(['kin/scripts/emit'],stdout=out,stderr=subprocess.STDOUT)
assert r.returncode==0
for name,args in [('restored-unit',['unit']),('restored-engine',['engine'])]:
 code,log=gate(name,args);assert code==0 and 'FAIL' not in log,(name,log[-2000:])
(a.output/'mutations.json').write_text(json.dumps(dict(mutants=results,exact_source_restoration=True,positive_unit_engine=True),indent=2)+'\n')
