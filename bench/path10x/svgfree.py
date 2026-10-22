#!/usr/bin/env python3
"""Compare frozen SVG-free Go libraries in one process with a shared allocator.

--before/--after name driver build roots (containing build/go). Standalone
entrypoints remain bench-doc and smalldocs.sh; this control isolates their
process-layout/heap-page noise. No runtime settings or engine code are changed.
"""
import argparse, json, os, shutil, statistics, subprocess
from pathlib import Path

REPO=Path(__file__).resolve().parents[2]
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('--before',type=Path,required=True);p.add_argument('--after',type=Path,required=True)
p.add_argument('--output',type=Path,required=True);p.add_argument('--pairs',type=int,default=11)
a=p.parse_args();assert 3<=a.pairs<=31,'use 3..31 alternating pairs'
work=a.output.resolve();work.mkdir(parents=True,exist_ok=True)
def disk():
    assert shutil.disk_usage(REPO).free>=10*1024**3,'STOP: less than 10 GiB free'
def run(args,**kw):
    disk();return subprocess.run(list(map(str,args)),check=True,timeout=900,**kw)
for label,source in [('before',a.before),('after',a.after)]:
    source=source.resolve()/'build/go';assert (source/'go.mod').is_file(),source
    for folder in source.iterdir():
        if not folder.is_dir():continue
        target=work/label/folder.name;shutil.copytree(folder,target,dirs_exist_ok=True)
        for path in target.rglob('*.go'):
            path.write_text(path.read_text().replace('"nome/','"dualnome/'+label+'/'))
# Keep the actual small-document embedder sequence, resolver and medium.
source=(REPO/'bench/path10x/smalldocsgo.go').read_text()
loop=source[source.index('\tfor i := 0; i < n; i++ {'):source.index('\telapsed :=')]
functions=''
for label in ('before','after'):
    body=loop.replace('nomeapi.',label+'api.').replace('resources.',label+'resources.').replace('wm.',label+'wm.')
    functions+='func '+label+'(dir,root string,n int)(int64,int64){var totalPages,totalBytes int64\n'+body+'\nreturn totalPages,totalBytes}\n'
main='''package main
import("fmt";"os";"path/filepath";"strings";"strconv";"syscall"
 beforeapi "dualnome/before/nome";beforeresources "dualnome/before/resources";beforewm "dualnome/before/wm"
 afterapi "dualnome/after/nome";afterresources "dualnome/after/resources";afterwm "dualnome/after/wm")
const base="https://example.org/d/"
func cpu()float64{var u syscall.Rusage;syscall.Getrusage(syscall.RUSAGE_SELF,&u);return float64(u.Utime.Sec+u.Stime.Sec)+float64(u.Utime.Usec+u.Stime.Usec)/1e6}
func main(){dir,root:=os.Args[1],os.Args[2];n,_:=strconv.Atoi(os.Args[3]);pairs,_:=strconv.Atoi(os.Args[4]);wp,wb:=before(dir,root,n);ap,ab:=after(dir,root,n);if wp!=ap||wb!=ab{panic("warm output counts differ")}
 for i:=0;i<pairs;i++{order:=[]string{"before","after"};if i%2==1{order=[]string{"after","before"}}
 for _,label:=range order{start:=cpu();var pages,bytes int64;if label=="before"{pages,bytes=before(dir,root,n)}else{pages,bytes=after(dir,root,n)};elapsed:=cpu()-start;if pages!=wp||bytes!=wb{panic("output counts differ")};fmt.Printf("%s %d %.6f %d %d\\n",label,i,elapsed,pages,bytes)}}}
'''
(work/'main.go').write_text(main+functions);(work/'go.mod').write_text('module dualnome\n\ngo 1.21\n')
small=work/'small';small.mkdir(exist_ok=True)
for i in range(200):
    with (small/f'doc{i}.html').open('wb') as out:run(['python3',REPO/'bench/path10x/smalldoc.py',i],stdout=out)
book=work/'book';book.mkdir(exist_ok=True)
with (book/'doc0.html').open('wb') as out:run(['python3',REPO/'kin/scripts/benchbook.py','48'],stdout=out)
env=dict(os.environ,GOCACHE=str(REPO/'.cache/go-build'),GOFLAGS='-trimpath')
run(['go','build','-o',work/'compare','.'],cwd=work,env=env)
result={}
for kind,folder,count in [('small',small,200),('book',book,1)]:
    completed=run([work/'compare',folder,REPO/'test',count,a.pairs],capture_output=True,text=True,env=env)
    (work/(kind+'.txt')).write_text(completed.stdout+completed.stderr)
    times={k:[] for k in ('before','after')};totals=set()
    for row in completed.stdout.splitlines():
        label,index,seconds,pages,size=row.split();times[label].append(float(seconds));totals.add((int(pages),int(size)))
    assert len(totals)==1 and all(len(v)==a.pairs for v in times.values())
    result[kind]={'samples':times,'pages_bytes':list(totals.pop()),**{k:{'min':min(v),'median':statistics.median(v)} for k,v in times.items()}}
    print(kind,json.dumps(result[kind]),flush=True)
(work/'results.json').write_text(json.dumps(result,indent=2)+'\n')
