#!/usr/bin/env python3
"""Append one independent WOFF2 Chrome reference, preserving earlier records."""
from pathlib import Path
import importlib.machinery, importlib.util,json,tempfile,os
ROOT=Path(__file__).resolve().parents[2];os.chdir(ROOT)
loader=importlib.machinery.SourceFileLoader('acceptance',str(ROOT/'kin/scripts/acceptance'));spec=importlib.util.spec_from_loader(loader.name,loader);a=importlib.util.module_from_spec(spec);loader.exec_module(a)
m=json.loads((a.CORPUS/'manifest.json').read_text());a.lint(m);d=next(d for d in m['documents'] if d['id']=='letter-woff2')
original=json.loads(a.REFERENCE.read_text());before=dict(original['documents'])
with tempfile.TemporaryDirectory(prefix='nome-woff2-reference-') as temp:
 work=Path(temp);server=a.FixtureServer();a.BASE_URL=server.origin;chrome=None
 try:
  chrome=a.Chrome(work,a.BASE_URL);pdf=work/'chrome.pdf';chrome.render(d,pdf)
  expected={'pages':a.page_count(pdf),'words':a.pdf_words(pdf),'rasters':a.raster(pdf,work/'chrome',m['raster']),'regions':a.regions(pdf,work/'chrome',d),'source_chrome':chrome.version}
  original['documents'][d['id']]=expected;original['fingerprints']=a.fingerprint()
  assert all(original['documents'][name]==value for name,value in before.items() if name!=d['id'])
  a.REFERENCE.write_text(json.dumps(original,sort_keys=True,separators=(',',':'))+'\n')
  print('Appended',d['id'],chrome.version,'preserving',len(before),'earlier records')
 finally:
  if chrome:chrome.close()
  server.close()
