#!/usr/bin/env python3
"""Explicitly record the supplementary inline-layout oracle; leaves the main corpus alone."""
import argparse, hashlib, json, runpy, tempfile
from pathlib import Path

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('--record',action='store_true',required=True)
parser.add_argument('--fixture',default='inline-layout',choices=['inline-layout','consumer-layout','nested-images','gradients','compositing','text'])
args=parser.parse_args()
api=runpy.run_path(str(Path(__file__).with_name('acceptance')),run_name='svg_reference_api')
api['disk_check']()
manifest=json.loads((api['CORPUS']/'manifest.json').read_text());api['lint'](manifest)
reference=api['CORPUS']/('svginput/'+args.fixture+'-reference.json')
old=json.loads(reference.read_text());document=old['spec']
with tempfile.TemporaryDirectory(prefix='nome-inline-oracle-') as tmp:
    oracle=dict(document,id=document.get('oracle_source',document['id']))
    work=Path(tmp);server=api['FixtureServer']([document['id']+'.html',oracle['id']+'.html'])
    chrome=api['Chrome'](work,server.origin)
    try:
        assert chrome.version==manifest['supplementary_chrome'],'Chrome version pin differs'
        chrome.render(oracle,work/'chrome.pdf')
        if document.get('word_source'):chrome.render(dict(document,id=document['word_source']),work/'words.pdf')
        actual={'chrome':chrome.version,
                'resources':{str(path.relative_to(api['CORPUS'].resolve())):hashlib.sha256(path.read_bytes()).hexdigest() for path in sorted(api['resource_closure'](api['CORPUS']/(document['id']+'.html')) | api['resource_closure'](api['CORPUS']/(oracle['id']+'.html'))) if path.is_relative_to(api['CORPUS'].resolve())},
                'sha256':hashlib.sha256((api['CORPUS']/(document['id']+'.html')).read_bytes()).hexdigest(),
                'spec':document,'pages':api['page_count'](work/'chrome.pdf'),
                'words':api['pdf_words'](work/'words.pdf' if document.get('word_source') else work/'chrome.pdf'),
                'rasters':api['raster'](work/'chrome.pdf',work/'actual',manifest['raster']),
                'regions':api['regions'](work/'chrome.pdf',work/'actual',document)}
        reference.write_text(json.dumps(actual,indent=2)+'\n')
    finally:
        chrome.close();server.close()
print(reference)
