"""D1458: structural diff of the supplementary Chrome references, 155 (old) vs 158 (new).

Usage, from the repository root:
  python3 docs/research/data/d1458/refdiff.py <old-dir>
<old-dir> holds the old copies by basename (manual-reference.json, *-reference.json,
chrome-reference.json). Each is diffed against its committed path. Prints every
differing leaf path (old -> new, truncated), or 'IDENTICAL (labels only)'. Version
labels (`chrome`, `renderer`, `source_chrome`) are reported separately as labels.
"""
import json,sys
from pathlib import Path
old_dir=Path(sys.argv[1])
paths=[Path('test/acceptance/manual-reference.json'),Path('test/vectorpath/chrome-reference.json')]+sorted(Path('test/acceptance/svginput').glob('*-reference.json'))
LABELS={'chrome','renderer','source_chrome'}
def walk(a,b,path,out,labels):
    if type(a)!=type(b):out.append((path,a,b));return
    if isinstance(a,dict):
        for k in sorted(set(a)|set(b)):
            if k not in a or k not in b:out.append((path+'/'+k,a.get(k,'<missing>'),b.get(k,'<missing>')))
            else:walk(a[k],b[k],path+'/'+k,out,labels)
    elif isinstance(a,list):
        if len(a)!=len(b):out.append((path+'[len]',len(a),len(b)))
        for i,(x,y) in enumerate(zip(a,b)):walk(x,y,path+'[%d]'%i,out,labels)
    elif a!=b:(labels if path.rsplit('/',1)[-1] in LABELS else out).append((path,a,b))
for p in paths:
    old=json.loads((old_dir/p.name).read_text());new=json.loads(p.read_text())
    out=[];labels=[];walk(old,new,'',out,labels)
    print('==',p,'IDENTICAL (labels only)' if not out else '%d changed leaves'%len(out))
    for path,a,b in labels:print('   label',path,a,'->',b)
    for path,a,b in out[:40]:print('   ',path,str(a)[:80],'->',str(b)[:80])
