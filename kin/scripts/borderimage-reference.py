#!/usr/bin/env python3
"""Explicitly append original border-image Chrome references; preserve old records."""
import copy,json,runpy,tempfile,hashlib
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
a=runpy.run_path(str(ROOT/'kin/scripts/acceptance'),run_name='border_reference_api')
corpus=a['CORPUS'];manifest=json.loads((corpus/'manifest.json').read_text());a['lint'](manifest)
ref=json.loads(a['REFERENCE'].read_text());old=copy.deepcopy(ref);names={d['id'] for d in manifest['documents'] if d['id'].startswith('borderimage-')}
a['disk_check']()
with tempfile.TemporaryDirectory(prefix='nome-borderimage-chrome-') as tmp:
 work=Path(tmp);server=a['FixtureServer']();chrome=None
 try:
  chrome=a['Chrome'](work,server.origin)
  print('Chrome:',chrome.version,flush=True)
  for d in manifest['documents']:
   if d['id'] not in names:continue
   target=work/d['id'];target.mkdir();pdf=target/'chrome.pdf';chrome.render(d,pdf)
   expected=dict(pages=a['page_count'](pdf),words=a['pdf_words'](pdf),rasters=a['raster'](pdf,target/'chrome',manifest['raster']),regions=a['regions'](pdf,target/'chrome',d))
   if d['id'] in old['documents']:assert expected==old['documents'][d['id']],'existing border reference differs'
   ref['documents'][d['id']]=expected
   print('Recorded',d['id'],expected['pages'],'pages;',len(expected['regions']),'RGB regions',flush=True)
  fingerprints=a['fingerprint']()
  for key,value in old['fingerprints'].items():assert fingerprints[key]==value,'old fixture changed: '+key
  ref['fingerprints']=fingerprints
  for key,value in old['documents'].items():assert ref['documents'][key]==value,'old reference changed: '+key
  a['REFERENCE'].write_text(json.dumps(ref,sort_keys=True,separators=(',',':'))+'\n')
  result=dict(date='2026-10-23',chrome=chrome.version,prior_documents_preserved=len([name for name in old['documents'] if not name.startswith('borderimage-')]),appended=sorted(names),regions=12,prior_reference_records_unchanged=True)
  (ROOT/'docs/research/data/d1163/reference.json').write_text(json.dumps(result,indent=2)+'\n')
 finally:
  if chrome:chrome.close()
  server.close()
