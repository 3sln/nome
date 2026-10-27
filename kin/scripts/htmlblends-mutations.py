#!/usr/bin/env python3
"""D1183 compiling assertion RED mutants, held locked through exact restoration."""
from pathlib import Path
import subprocess,os,hashlib,json,gzip,shutil,re,argparse
repo=Path(__file__).resolve().parents[2];os.chdir(repo);out=repo/'docs/research/data/d1183';lock=repo/'.mutation-lock';lock.mkdir();env=dict(os.environ,LC_ALL='en_US.UTF-8');results=[]
mutants=[('discard-html-blend-mode','kin/emitloop.kin','(bv-pack alpha mode isolated)','(bv-pack alpha (rem mode 1) isolated)',1,'engine'),('discard-html-isolation','kin/emitloop.kin','(if (== (pa-makes-context order g) 1) (set isolated 1))','(if (== (pa-makes-context order g) 1) (set isolated 0))',1,'engine'),('inherit-svg-blend-properties','kin/svgstyle.kin','(if (>= p 54) (return 0))','(if (>= p 54) (return 1))',1,'unit'),('lose-svg-image-isolation','kin/svgpaint.kin','(defn ^I32 sg-isolate-image [^:mut ^Cells tape ^I32 mode]\n (if (== mode 1) (return 0))','(defn ^I32 sg-isolate-image [^:mut ^Cells tape ^I32 mode]\n (if (>= mode 0) (return 0))',1,'image-pixels'),('lose-svg-blend-opacity','kin/svgimage.kin','(or (== blend 0) (< alpha 255))','(== blend 0)',2,'opacity-pixels')]
parser=argparse.ArgumentParser();parser.add_argument('--only-engine',action='store_true');args=parser.parse_args();all_names=[row[0] for row in mutants]
if args.only_engine:
 mutants=[row for row in mutants if row[-1]=='engine'];selected={row[0] for row in mutants};results=[row for row in json.loads((out/'mutations.json').read_text()) if row['name'] not in selected]
 assert all(hashlib.sha256(Path(row['path']).read_bytes()).hexdigest()==row['source_sha256'] for row in results)
original={path:Path(path).read_bytes() for _,path,*_ in mutants}
def run(label,args):
 assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
 log=Path('/tmp/nome-g-d1183-mutant-'+label+'.txt')
 with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900',*args],stdout=f,stderr=subprocess.STDOUT,env=env)
 text=log.read_text();name='mutant-'+label+'.txt.gz'
 with gzip.open(out/name,'wb') as f:f.write(log.read_bytes())
 return r.returncode,text,name
try:
 code,text,log=run('positive-engine',['bb','engine','CSS blend:','-v']);assert code==0 and 'FAIL' not in text
 if not args.only_engine:
  code,text,log=run('positive-unit',['bb','unit','go']);assert code==0 and 'FAIL' not in text
  driver=Path('/private/tmp/nome-d1183-current-driver').read_text().strip();code,text,log=run('positive-pixels',['kin/scripts/htmlblends-proof','--drivers',driver,'--before','/private/tmp/nome-d1183-before','--output','/private/tmp/nome-d1183-mutant-positive.json']);assert code==0 and 'FAIL' not in text
 for label,path,before,after,count,kind in mutants:
  source=original[path].decode();assert source.count(before)==count,(label,source.count(before));Path(path).write_text(source.replace(before,after,count))
  try:
   if kind.endswith('pixels'):
    code,text,log=run(label+'-emit',['bb','emit']);assert code==0 and 'FAIL' not in text
    code,text,log=run(label+'-build',['bb','driver','build']);assert code==0 and 'FAIL' not in text
    matches=re.findall(r'(?:into )?(/Users/\S+)',text);driver=next(p for p in reversed(matches) if (Path(p)/'driver-go').exists())
    code,text,log=run(label,['kin/scripts/htmlblends-proof','--drivers',driver,'--before','/private/tmp/nome-d1183-before','--output','/private/tmp/nome-d1183-mutant-proof.json']);expected='SVG external transparent root' if kind=='image-pixels' else 'SVG blend and opacity applied once';red=code!=0 and 'AssertionError:' in text and repr(expected) in text
   elif kind=='unit':
    code,text,log=run(label,['bb','unit','go']);red=code!=0 and '--- FAIL:' in text and 'child blend defaults to normal' in text
   else:
    code,text,log=run(label,['bb','engine','CSS blend:','-v']);red=code!=0 and 'want "' in text and 'got  "' in text
   assert not any(x in text for x in ['undefined:','error CS','could not compile','panic:','panicked at','----- Error','# nome/']),text[-3000:]
   results.append(dict(name=label,path=path,source_sha256=hashlib.sha256(original[path]).hexdigest(),compiled_assertion_red=red,exit=code,log=log));print(label,'compiling assertion RED',red,flush=True);assert red,text[-4000:]
  finally:Path(path).write_bytes(original[path])
finally:
 for path,data in original.items():Path(path).write_bytes(data)
 code,text,log=run('restore',['bb','emit']);assert code==0 and 'FAIL' not in text
 assert all(Path(path).read_bytes()==data for path,data in original.items())
 results.sort(key=lambda row:all_names.index(row['name']))
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n');lock.rmdir()
