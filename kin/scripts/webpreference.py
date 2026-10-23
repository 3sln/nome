#!/usr/bin/env python3
"""Append WebP Chrome references while preserving the existing forty records."""
from pathlib import Path
import json, os, runpy, tempfile
ROOT=Path(__file__).resolve().parents[2]
os.chdir(ROOT)
a=runpy.run_path(str(ROOT/'kin/scripts/acceptance'),run_name='webp_reference_api')
m=json.loads((a['CORPUS']/'manifest.json').read_text());a['lint'](m)
names={'webp-lossless','webp-lossy','webp-first-frame'}
docs=[d for d in m['documents'] if d['id'] in names];assert len(docs)==3
original=json.loads(a['REFERENCE'].read_text());before=dict(original['documents'])
with tempfile.TemporaryDirectory(prefix='nome-webp-reference-') as temp:
 work=Path(temp);server=a['FixtureServer']();chrome=None
 try:
  chrome=a['Chrome'](work,server.origin)
  for d in docs:
   pdf=work/(d['id']+'.pdf');chrome.render(d,pdf)
   expected={'pages':a['page_count'](pdf),'words':a['pdf_words'](pdf),
     'rasters':a['raster'](pdf,work/d['id'],m['raster']),
     'regions':a['regions'](pdf,work/d['id'],d),'source_chrome':chrome.version}
   original['documents'][d['id']]=expected
  original['fingerprints']=a['fingerprint']()
  assert all(original['documents'][name]==value for name,value in before.items() if name not in names)
  a['REFERENCE'].write_text(json.dumps(original,sort_keys=True,separators=(',',':'))+'\n')
  print('Appended three WebP documents;',chrome.version,'preserving',len(before.keys()-names),'earlier records')
 finally:
  if chrome:chrome.close()
  server.close()
