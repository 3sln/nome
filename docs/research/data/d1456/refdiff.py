"""D1456: compare a scratch Chrome capture against the committed acceptance reference.

Usage, from the repository root:
  python3 docs/research/data/d1456/refdiff.py kin/scripts/acceptance test/acceptance/chrome-reference.json <scratch>/chrome-new.json
Prints, per changed record, which fields differ, page counts, page-size changes,
max MAE / ink difference through the harness's own compare(), word edits and
region scores. 'identical N changed M' closes the report.
"""
import json,sys,runpy,base64,zlib
from pathlib import Path
api=runpy.run_path(sys.argv[1],run_name='x')
old=json.load(open(sys.argv[2]));new=json.load(open(sys.argv[3]))
print('old',old['chrome'],'new',new['chrome'])
for k in ('fingerprints','raster','schema'):print(k,'same' if old[k]==new[k] else 'DIFF')
manifest=json.load(open('test/acceptance/manifest.json'))
same=0;rows=[]
for d in manifest['documents']:
    i=d['id'];a=old['documents'][i];b=new['documents'][i]
    if a==b: same+=1;continue
    parts=[k for k in sorted(set(a)|set(b)) if a.get(k)!=b.get(k)]
    r=api['compare'](b,a,manifest['raster'],1.0)
    pp=r.get('per_page',[])
    import difflib
    sm=difflib.SequenceMatcher(None,a['words'],b['words'],autojunk=False)
    edits=[(op,a['words'][i1:i2],b['words'][j1:j2]) for op,i1,i2,j1,j2 in sm.get_opcodes() if op!='equal']
    sizes=[(p['width'],p['height']) for p in a['rasters']]!=[(p['width'],p['height']) for p in b['rasters']]
    rows.append(i)
    print(f"{i:32} parts={parts} pages {a['pages']}->{b['pages']} size_changed={sizes} maxMAE={max((p['mae'] for p in pp),default=0):.5f} maxInk={max((p['ink_diff'] for p in pp),default=0):.4f} text_edits={edits[:6]} fails={r['failures']}")
    if a.get('regions')!=b.get('regions'):
        print('   regions',api['compare_regions'](b.get('regions',[]),a.get('regions',[]),d)[1])
print('identical',same,'changed',len(rows))
