#!/usr/bin/env python3
"""D1182 compiling assertion and native-PDF RED mutants, exactly restored."""
from pathlib import Path
import subprocess,os,hashlib,json,gzip,shutil,re
repo=Path(__file__).resolve().parents[2];os.chdir(repo);out=repo/'docs/research/data/d1182';lock=repo/'.mutation-lock';lock.mkdir();env=dict(os.environ,LC_ALL='en_US.UTF-8');results=[]
mutants=[('truncate-physical-page-to-viewport','kin/pageeffect.kin','(set px (* w 16))','(set px (* 51200 16))'),('drop-context-mask','kin/maskeffect.kin','(if (== active 0) (return 0))','(if (>= active 0) (return 0))'),('discard-intrinsic-less-gradient','kin/paintfill.kin','(if (< (cells-at bgl (+ at 1)) 0) (cells-push under -1)','(if (< nw 0) (cells-push under -1)'),('interpret-luminance-as-alpha','kin/htmlmask.kin','(if (== mode-key 1) (set mode 0))','(if (== mode-key 1) (set mode 1))'),('compose-exclude-as-add','kin/htmlmask.kin','(if (== operation 6) (hm-group 11 gray next)','(if (== operation 6) (hm-group 2 gray next)'),('confuse-origin-and-clip-boxes','kin/maskvalue.kin','(if (== origin 1) (return (ma-origin-used value 1)))','(if (== origin 1) (return (ma-clip-used value 1)))'),('lose-css-svg-image-viewport','kin/svgimage.kin','(if (>= gray 2) (set painted (sg-paint-css-image','(if (>= gray 999) (set painted (sg-paint-css-image')]
original={path:Path(path).read_bytes() for _,path,*_ in mutants}
def run(label,args):
 assert shutil.disk_usage(repo).free>=10*1024**3,'STOP disk floor'
 log=Path('/tmp/nome-g-d1182-mutant-'+label+'.txt')
 with log.open('w') as f:r=subprocess.run(['kin/scripts/cap','900',*args],stdout=f,stderr=subprocess.STDOUT,env=env)
 text=log.read_text();name='mutant-'+label+'.txt.gz'
 with gzip.open(out/name,'wb') as f:f.write(log.read_bytes())
 return r.returncode,text,name
try:
 for label,path,before,after in mutants:
  source=original[path].decode();assert before in source;Path(path).write_text(source.replace(before,after,1))
  try:
   if label=='truncate-physical-page-to-viewport':
    code,text,log=run(label,['bb','unit']);red=code!=0 and 'FAIL' in text and 'actual page right edge' in text
   elif label=='lose-css-svg-image-viewport':
    code,text,log=run(label+'-emit',['bb','emit']);assert code==0 and 'FAIL' not in text
    code,text,log=run(label+'-build',['bb','driver','build']);assert code==0 and 'FAIL' not in text
    matches=re.findall(r'(?:into )?(/Users/\S+)',text);driver=next(p for p in reversed(matches) if (Path(p)/'driver-go').exists())
    code,text,log=run(label,['kin/scripts/htmlmasks-proof','--drivers',driver,'--before','/private/tmp/nome-d1182-before','--output','/private/tmp/nome-d1182-mutant-proof.json'])
    red=code!=0 and 'AssertionError:' in text and "'region_failures': ['region colour/ink']" in text
   else:
    code,text,log=run(label,['bb','engine','HTML mask:','-v']);red=code!=0 and 'want "' in text and 'got  "' in text
   assert not any(x in text for x in ['undefined:','error CS','could not compile','panic:','----- Error','# nome/']),text[-3000:]
   if label!='truncate-physical-page-to-viewport':assert 'panicked at' not in text
   results.append(dict(name=label,path=path,source_sha256=hashlib.sha256(original[path]).hexdigest(),compiled_assertion_red=red,exit=code,log=log));print(label,'compiling assertion RED',red,flush=True);assert red,text[-4000:]
  finally:Path(path).write_bytes(original[path])
finally:
 for path,data in original.items():Path(path).write_bytes(data)
 code,text,log=run('restore',['bb','emit']);assert code==0 and 'FAIL' not in text
 assert all(Path(path).read_bytes()==data for path,data in original.items())
 (out/'mutations.json').write_text(json.dumps(results,indent=2)+'\n')
 lock.rmdir()
