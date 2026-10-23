#!/usr/bin/env python3
"""Interleaved smalldocs before/after samples and independent PDF identity.

Pass two `kin/scripts/driver build` directories (before then after).
Uses the existing smalldocs harnesses and nome's bounded Go cache.
"""
from pathlib import Path
import argparse,hashlib,json,os,resource,shutil,statistics,subprocess,tempfile,time
ROOT=Path(__file__).resolve().parents[2]
p=argparse.ArgumentParser();p.add_argument('before',type=Path);p.add_argument('after',type=Path);p.add_argument('--docs',type=int,default=100);p.add_argument('--runs',type=int,default=11);p.add_argument('--output',type=Path,required=True);args=p.parse_args()
before,after=args.before.resolve(),args.after.resolve();os.chdir(ROOT)
env=os.environ.copy();env.update(GOCACHE=str(ROOT/'.cache/go-build'),GOFLAGS='-trimpath',LC_ALL='en_US.UTF-8',LC_CTYPE='en_US.UTF-8',LANG='en_US.UTF-8')
def run(cmd,**kw):return subprocess.run(list(map(str,cmd)),check=True,stdout=subprocess.PIPE,stderr=subprocess.PIPE,env=env,**kw)
def disk():
 if shutil.disk_usage(ROOT).free<10*1024**3:raise RuntimeError('disk below 10 GiB')
record={'docs_per_batch':args.docs,'runs':args.runs,'before':str(before),'after':str(after),'samples':[],'identity':[]}
with tempfile.TemporaryDirectory(prefix='nome-woff2-bench-') as temp:
 work=Path(temp);docs=work/'docs';docs.mkdir()
 for i in range(args.docs):(docs/f'doc{i}.html').write_bytes(run(['python3',ROOT/'bench/path10x/smalldoc.py',i]).stdout)
 bins={}
 flags=run([ROOT/'kin/scripts/driver','rustflags']).stdout.decode().split()
 for label,path in [('before',before),('after',after)]:
  for lang in ['go','rust']:
   disk();dst=work/(label+'-'+lang);shutil.copytree(path/'build'/lang,dst)
   binary=work/(label+'-'+lang+'-batch');bins[label,lang]=binary
   if lang=='go':
    shutil.copyfile(ROOT/'bench/path10x/smalldocsgo.go',dst/'main.go');run(['go','build','-o',binary,'.'],cwd=dst)
   else:
    shutil.copyfile(ROOT/'bench/path10x/smalldocs.rs',dst/'main.rs');run(['rustc','--edition','2021',*flags,'main.rs','-o',binary],cwd=dst)
 for rep in range(args.runs):
  for lang in ['go','rust']:
   for label in (['before','after'] if rep%2==0 else ['after','before']):
    disk();usage=resource.getrusage(resource.RUSAGE_CHILDREN);load=os.getloadavg();t=time.perf_counter();r=run([bins[label,lang],docs,ROOT/'test',args.docs]);elapsed=time.perf_counter()-t;end=resource.getrusage(resource.RUSAGE_CHILDREN)
    row={'run':rep,'lang':lang,'variant':label,'wall_seconds':elapsed,'cpu_seconds':end.ru_utime+end.ru_stime-usage.ru_utime-usage.ru_stime,'load_before':load,'stderr':r.stderr.decode().strip()};record['samples'].append(row);print(lang,label,rep,round(row['cpu_seconds'],6),flush=True)
 # Every small document must still match the frozen Go PDF in every host.
 for i in range(args.docs):
  disk();source=docs/f'doc{i}.html';params=['--stage=render','--base=https://example.org/d/','--root='+str(ROOT/'test'),str(source)];baseline=run([before/'driver-go',*params]).stdout
  for lang in ['go','rust','java','csharp']:
   binary=after/('render-java' if lang=='java' else 'driver-'+lang);actual=run([binary,*params]).stdout;assert actual==baseline,(i,lang)
  record['identity'].append({'id':i,'sha256_integer_stream':hashlib.sha256(baseline).hexdigest()})
 record['summary']={}
 for lang in ['go','rust']:
  for label in ['before','after']:
   rows=[r for r in record['samples'] if r['lang']==lang and r['variant']==label]
   record['summary'][lang+'-'+label]={metric:{'min':min(r[metric] for r in rows),'median':statistics.median(r[metric] for r in rows)} for metric in ['cpu_seconds','wall_seconds']}
args.output.write_text(json.dumps(record,indent=2)+'\n');print(json.dumps(record['summary'],indent=2),flush=True);print('All',args.docs,'PDFs match the frozen driver in all four hosts',flush=True)
