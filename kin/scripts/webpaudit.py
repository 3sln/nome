#!/usr/bin/env python3
"""Frozen-driver PDF audit: all pre-existing HTML, small documents and books."""
from pathlib import Path
import argparse,base64,hashlib,json,os,shutil,subprocess,tempfile,time
ROOT=Path(__file__).resolve().parents[2]
p=argparse.ArgumentParser();p.add_argument('before',type=Path);p.add_argument('after',type=Path);p.add_argument('--output',type=Path,required=True);args=p.parse_args()
os.chdir(ROOT);before,after=args.before.resolve(),args.after.resolve()
env=os.environ.copy();env.update(LC_ALL='en_US.UTF-8',LC_CTYPE='en_US.UTF-8',LANG='en_US.UTF-8')
def run(cmd):return subprocess.run(list(map(str,cmd)),check=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE,env=env,timeout=180).stdout
def disk():
 if shutil.disk_usage(ROOT).free<10*1024**3:raise RuntimeError('disk below10GiB')
rows={};changed=[];t=time.monotonic()
with tempfile.TemporaryDirectory(prefix='nome-webp-audit-') as temp:
 work=Path(temp);inputs=[]
 tracked=run(['git','ls-tree','-r','--name-only','HEAD','test']).decode().splitlines()
 for name in tracked:
  if not name.endswith('.html'):continue
  source=ROOT/name
  # Same resolver mapping as the acceptance runner for all ordinary acceptance
  # documents; standalone module/render fixtures use their own resource folder.
  resource_root=ROOT/'test/acceptance' if name.startswith('test/acceptance/') else source.parent
  inputs.append((name,source,resource_root))
 svg=base64.b64encode((ROOT/'test/acceptance/assets/svg/logo.svg').read_bytes()).decode()
 for seed in range(200):
  source=work/f'small-{seed}.html';body=run(['python3','bench/path10x/smalldoc.py',seed]);source.write_bytes(body);inputs.append((f'small/{seed}',source,ROOT/'test'))
  if seed%2==0:
   source=work/f'svg-{seed}.html';source.write_text(body.decode().replace('<header>','<header><img width="48" height="36" alt="Nome logo" src="data:image/svg+xml;base64,'+svg+'">',1));inputs.append((f'svg/{seed}',source,ROOT/'test'))
 for chapters in (3,6,12,24,48,96,192):
  source=work/f'book-{chapters}.html';source.write_bytes(run(['python3','kin/scripts/benchbook.py',chapters]));inputs.append((f'book/{chapters}',source,ROOT/'test'))
 for index,(name,source,resource_root) in enumerate(inputs):
  disk();options=['--stage=render','--base=https://example.org/d/','--root='+str(resource_root),source]
  baseline=run([before/'driver-go',*options]);want=hashlib.sha256(baseline).hexdigest();current=None
  row={'source_sha256':hashlib.sha256(source.read_bytes()).hexdigest(),'resolver_root':str(resource_root.relative_to(ROOT)),'before_integer_stream_sha256':want,'hosts':{}}
  for host in ('go','rust','java','csharp'):
   binary=after/('render-java' if host=='java' else 'driver-'+host);actual=run([binary,*options]);digest=hashlib.sha256(actual).hexdigest()
   if current is None:current=actual
   else:assert actual==current,(name,host,'host difference')
   row['hosts'][host]=digest
  if current!=baseline:
   changed.append(name)
   # Keep the two concrete changed PDFs in the temporary work folder for
   # independent dictionary inspection; record hashes, never commit the PDFs.
   for tag,stream in [('before',baseline),('after',current)]:
    cells=stream.split();pdf=bytes(map(int,cells[1:]));assert int(cells[0])==len(pdf)
    row[tag+'_pdf_sha256']=hashlib.sha256(pdf).hexdigest()
  rows[name]=row
  if index%25==0:print(index+1,'/',len(inputs),'four-host comparisons; changed',len(changed),flush=True)
 result={'base_commit':run(['git','rev-parse','HEAD']).decode().strip(),'inputs':len(inputs),'comparisons':len(inputs)*4,'hosts':4,'changed':changed,'host_differences':0,'wall_seconds':time.monotonic()-t,'pdfs':rows}
 args.output.write_text(json.dumps(result,indent=2)+'\n');print('Completed',len(inputs),'inputs;',len(changed),'intentional changes;',len(inputs)-len(changed),'unchanged PDFs; zero host differences',flush=True)
