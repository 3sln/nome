#!/usr/bin/env python3
"""Measure pinned type raster phases without changing acceptance limits."""
from pathlib import Path
import runpy,argparse,json,tempfile,hashlib
api=runpy.run_path(str(Path(__file__).with_name('acceptance')),run_name='alignment_document_font_audit')
p=argparse.ArgumentParser();p.add_argument('--drivers',type=Path,required=True);p.add_argument('--output',type=Path,required=True);a=p.parse_args();api['disk_check']();root=api['CORPUS'];source=(root/'type-alignment-register.html').read_text().replace('font:20px/','font:20.25px/').replace('background:#f8faff','background:#fff');path=root/'aligninput/document-font-audit.html';assert not path.exists()
manifest=json.loads((root/'manifest.json').read_text());doc=next(x for x in manifest['documents'] if x['id']=='type-alignment-register');results=[]
try:
 path.write_text(source.replace('url(fonts/','url(../fonts/'))
 with tempfile.TemporaryDirectory(prefix='nome-alignment-document-font-audit-') as tmp:
  w=Path(tmp);server=api['FixtureServer'](['aligninput/document-font-audit.html']);chrome=api['Chrome'](w,server.origin)
  try:
   for size in [20.125,19.875,19.75,22.75,16.375,17.25,19.375,14.25]:
    api['disk_check']();path.write_text(source.replace('font:20.25px/','font:'+str(size)+'px/').replace('url(fonts/','url(../fonts/'));api['run'](['node',Path(__file__).with_name('acceptance-chrome.mjs'),chrome.endpoint,server.origin+'/aligninput/document-font-audit.html?size='+str(size),w/'chrome.pdf']);api['nome_pdf'](a.drivers,dict(id='aligninput/document-font-audit'),w/'nome.pdf')
    values={}
    for name in ['chrome','nome']:
     pdf=w/(name+'.pdf');values[name]=dict(pages=api['page_count'](pdf),words=api['pdf_words'](pdf),rasters=api['raster'](pdf,w/name,manifest['raster']),regions=api['regions'](pdf,w/name,doc))
    result=api['compare'](values['nome'],values['chrome'],manifest['raster'],0);failures,scores=api['compare_regions'](values['nome']['regions'],values['chrome']['regions'],doc);result['regions']=scores;result['failures']+=failures
    results.append(dict(size=size,source_sha256=hashlib.sha256(path.read_bytes()).hexdigest(),comparison=result));print(size,result,flush=True)
    a.output.write_text(json.dumps(dict(chrome=chrome.version,template_sha256=hashlib.sha256(source.encode()).hexdigest(),results=results),indent=2)+'\n')
  finally:chrome.close();server.close()
finally:path.unlink()
