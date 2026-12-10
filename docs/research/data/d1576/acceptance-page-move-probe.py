import runpy,json,copy,zlib,base64,sys
from pathlib import Path
repo=Path(sys.argv[1])
api=runpy.run_path(str(repo/'kin/scripts/acceptance'),run_name='probe')
ref=json.loads((repo/'test/acceptance/chrome-reference.json').read_text())['documents']
man=json.loads((repo/'test/acceptance/manifest.json').read_text())
settings=man['raster'];tile=settings['tile']
def grid(p):
    return bytearray(zlib.decompress(base64.b64decode(p['ink']))),(p['width']+tile-1)//tile
def put(p,g):p['ink']=base64.b64encode(zlib.compress(bytes(g))).decode()
for name in ('letter-multipage','invoice-multipage','report-audit','statement-bank','report-toc','letter-inline-fragments'):
    src=ref[name]
    doc=[d for d in man['documents'] if d['id']==name][0]
    s=dict(settings);s.update(doc.get('raster',{}))
    for lines in (1,2,4):
        band=6*lines  # 24 CSS px per text line at tile 4
        m=copy.deepcopy(src)
        g1,w=grid(m['rasters'][0]);g2,_=grid(m['rasters'][1])
        rows1=len(g1)//w;rows2=len(g2)//w
        # last inked row of page 1
        last=max(y for y in range(rows1) if any(g1[y*w:(y+1)*w]))
        first2=min(y for y in range(rows2) if any(g2[y*w:(y+1)*w]))
        moved=g1[(last-band+1)*w:(last+1)*w]
        g1[(last-band+1)*w:(last+1)*w]=bytes(band*w)
        # page 2: insert band at first inked row, push the rest down
        g2=g2[:first2*w]+moved+g2[first2*w:]
        g2=g2[:rows2*w]
        put(m['rasters'][0],g1);put(m['rasters'][1],g2)
        r=api['compare'](m,src,s,man.get('max_text_diff',0.0))
        print(name,lines,'lines moved ->',r['failures'],['%.4f/%.3f'%(p['mae'],p['ink_diff']) for p in r['per_page'][:2]],'limits',s['max_mae'],s['max_ink_diff'])
