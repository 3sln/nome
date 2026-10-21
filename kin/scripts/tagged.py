#!/usr/bin/env python3
"""Independent tagged-PDF graph/content checks, using qpdf's PDF parser.

Accept a PDF or bb driver's integer row. ISO 32000-1 14.7/14.8:
parent links, standard roles, ParentTree inverses, stream scopes, MCID coverage.
--structure also requires drawing coverage and annotation ownership;
--complete additionally requires author-supplied language and Figure alternatives.
This is structural validation, not a claim of full PDF/UA certification.
"""
import base64
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path

ROLES = set('Document Part Art Sect Div BlockQuote Caption TOC TOCI Index NonStruct Private P H H1 H2 H3 H4 H5 H6 L LI Lbl LBody Table TR TH TD THead TBody TFoot Span Quote Note Reference BibEntry Code Link Annot Ruby RB RT RP Warichu WT WP Figure Formula Form'.split())


def validate(path, complete=False, fixture=False, structure=False):
    raw = Path(path).read_bytes()
    with tempfile.TemporaryDirectory(prefix='nome-tagged-') as tmp:
        pdf = Path(tmp) / 'document.pdf'
        if not raw.startswith(b'%PDF-'):
            row = list(map(int, raw.split()))
            assert row[0] == len(row) - 1, 'driver byte count'
            raw = bytes(row[1:])
        pdf.write_bytes(raw)
        subprocess.run(['qpdf', '--check', str(pdf)], check=True, capture_output=True)
        data = json.loads(subprocess.check_output([
            'qpdf', '--json', '--json-stream-data=inline', '--decode-level=all', str(pdf)]))
    objs = data['qpdf'][1]

    def obj(ref):
        return objs['obj:' + ref]['value']

    catalog = obj(objs['trailer']['value']['/Root'])
    assert catalog['/MarkInfo']['/Marked'] is True, 'MarkInfo'
    rootref = catalog['/StructTreeRoot']
    root = obj(rootref)
    assert root['/Type'] == '/StructTreeRoot'
    nums = obj(root['/ParentTree'])['/Nums']
    assert len(nums) % 2 == 0
    parents = dict(zip(nums[::2], nums[1::2]))
    assert list(parents) == sorted(set(parents)), 'ordered unique ParentTree keys'
    seen, refs, annotations = set(), {}, {}
    elements = []

    def visit(ref, parent):
        assert ref not in seen, 'structure cycle / repeated child'
        seen.add(ref)
        el = obj(ref)
        assert el['/Type'] == '/StructElem' and el['/P'] == parent
        assert el['/S'][1:] in ROLES, 'non-standard structure role'
        elements.append(el)
        kids = el.get('/K', [])
        if not isinstance(kids, list):
            kids = [kids]
        for kid in kids:
            if isinstance(kid, str):
                visit(kid, ref)
            elif kid['/Type'] == '/MCR':
                stream = kid.get('/Stm', obj(kid['/Pg'])['/Contents'])
                key = (stream, kid['/MCID'])
                assert key not in refs, 'duplicate MCR'
                refs[key] = (ref, el['/S'], kid['/Pg'])
            elif kid['/Type'] == '/OBJR':
                assert el['/S'] == '/Link', 'OBJR parent must be Link'
                ar = kid['/Obj']
                assert ar in obj(kid['/Pg']).get('/Annots', []), 'OBJR source page'
                assert ar not in annotations
                annotations[ar] = ref
            else:
                raise AssertionError('unknown structure kid')

    for child in root['/K']:
        visit(child, rootref)
    if fixture:
        table = next(e for e in elements if e['/S'] == '/Table')
        kinds = [obj(k)['/S'] for k in table['/K'] if isinstance(k, str)]
        assert kinds.index('/Caption') < kinds.index('/TBody'), 'caption source order'
    if complete or structure:
        group_children = {
            '/L': {'/LI', '/Caption'}, '/LI': {'/Lbl', '/LBody'},
            '/Table': {'/TR', '/THead', '/TBody', '/TFoot', '/Caption'},
            '/THead': {'/TR'}, '/TBody': {'/TR'}, '/TFoot': {'/TR'},
            '/TR': {'/TH', '/TD'},
        }
        for el in elements:
            allowed = group_children.get(el['/S'])
            if allowed is not None:
                assert all(isinstance(k, str) and obj(k)['/S'] in allowed
                           for k in el['/K']), 'invalid grouping child: ' + el['/S']
    if complete:
        assert catalog.get('/Lang', '') not in ('', 'u:'), 'document language'
        for e in elements:
            if e['/S'] == '/Figure':
                assert len(e.get('/Alt', 'u:')[2:]) > 0 or len(e.get('/ActualText', 'u:')[2:]) > 0, 'figure without alternative'
    if fixture:
        text = ''.join(e.get('/ActualText', 'u:')[2:] for e in elements)
        assert 'Uno שלום dos, office.' in text, 'logical bidi reading order'
        assert 'Running brand' not in text, 'running head entered the tree'
        alternatives = [e.get('/Alt', 'u:')[2:] for e in elements]
        assert 'Generated ¡logo' in alternatives, 'generated image alternative'
    streams = {}
    for page in data['pages']:
        pg = page['object']
        pd = obj(pg)
        streams[pd['/Contents']] = (pd['/StructParents'], pg)
    for ref, v in objs.items():
        if 'stream' in v:
            d = v['stream']['dict']
            if '/StructParents' in d:
                streams[ref[4:]] = (d['/StructParents'], None)
    marks, artifacts = set(), 0
    for stream, (scope, pg) in streams.items():
        content = base64.b64decode(objs['obj:' + stream]['stream']['data']).decode('latin1')
        stack = []
        # Strings in nome's streams are hex strings. Names and dictionaries
        # are tokenized as one BDC header before checking drawing operators.
        tokens = re.finditer(r'(/\w+)\s*<<(.*?)>>\s*BDC|(/\w+)\s+BMC|\bEMC\b|\b(?:TJ|Tj|Do|f\*?|S)\b', content, re.S)
        for token in tokens:
            if token.group(1):
                role, props = token.group(1, 2)
                if role == '/Artifact':
                    subtype = re.search(r'/Subtype\s+/(Header|Footer)', props)
                    if subtype:
                        end = content.find('EMC', token.end())
                        part = content[token.end():end]
                        matrix = re.search(r'1 0 0 1 [-0-9.]+ ([-0-9.]+) Tm', part)
                        if matrix:
                            d = objs['obj:' + stream]['stream']['dict']
                            height = obj(pg)['/MediaBox'][3] if pg else d['/BBox'][3]
                            y = float(matrix[1])
                            assert (y > height / 2) == (subtype[1] == 'Header'), 'pagination subtype disagrees with placement'
                    stack.append('artifact')
                    artifacts += 1
                else:
                    mcid = re.search(r'/MCID\s+(\d+)', props)
                    assert mcid, 'structure mark without MCID'
                    key = (stream, int(mcid[1]))
                    assert key not in marks and key in refs, 'unregistered/reused MCID'
                    owner, expected, page = refs[key]
                    assert role == expected and (pg is None or pg == page)
                    assert parents[scope][key[1]] == owner, 'ParentTree is not inverse of MCR'
                    marks.add(key)
                    stack.append('content')
            elif token.group(3):
                assert token.group(3) == '/Artifact'
                stack.append('artifact')
                artifacts += 1
            elif token[0] == 'EMC':
                assert stack, 'unmatched EMC'
                stack.pop()
            elif complete or structure:
                # Opacity Form invocations lead to independently checked streams.
                if token[0] == 'Do' and re.search(r'/Fm\d+\s*$', content[:token.start()]):
                    continue
                assert stack, 'unclassified drawing operator ' + token[0]
        assert not stack, 'unclosed marked content'
        used = {i for s, i in marks if s == stream}
        for i, ref in enumerate(parents[scope]):
            assert ref is None or i in used, 'ParentTree entry without content'
    assert marks == set(refs), 'MCR without content'
    if complete or structure:
        all_links = {ar for page in data['pages'] for ar in obj(page['object']).get('/Annots', [])
                     if obj(ar).get('/Subtype') == '/Link'}
        assert all_links == set(annotations), 'each link annotation must have one OBJR'
    for ar, owner in annotations.items():
        annotation = obj(ar)
        assert annotation['/Subtype'] == '/Link'
        assert parents[annotation['/StructParent']] == owner, 'annotation ParentTree inverse'
    print(f'  ok tagged: {len(seen)} elements, {len(marks)} MCIDs, {artifacts} artifacts, {len(annotations)} OBJRs: {path}')


if __name__ == '__main__':
    complete = '--complete' in sys.argv
    fixture = '--fixture' in sys.argv
    structure = '--structure' in sys.argv
    for path in sys.argv[1:]:
        if not path.startswith('--'):
            validate(path, complete, fixture, structure)
