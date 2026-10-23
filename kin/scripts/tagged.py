#!/usr/bin/env python3
"""Independent tagged-PDF graph/content checks, using qpdf's PDF parser.

Accept a PDF or bb driver's integer row. ISO 32000-1 14.7/14.8:
parent links, standard roles, ParentTree inverses, stream scopes, MCID coverage.
--structure also requires drawing coverage and annotation ownership;
--complete additionally requires author-supplied language and Figure alternatives.
Profile mode also checks metadata, colour, embedded fonts and drawn-CID
Unicode coverage. These checks do not certify the full PDF/A or PDF/UA rules.
"""
import base64
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path

ROLES = set('Document Part Art Sect Div BlockQuote Caption TOC TOCI Index NonStruct Private P H H1 H2 H3 H4 H5 H6 L LI Lbl LBody Table TR TH TD THead TBody TFoot Span Quote Note Reference BibEntry Code Link Annot Ruby RB RT RP Warichu WT WP Figure Formula Form'.split())


# Inserted into tagged.py after the storage commit.

def replacement_text(props):
    # ISO 32000-1 14.9.4 permits a replacement-text marked-content span
    # inside an already classified paint scope, without a second MCID.
    match = re.fullmatch(r'\s*/ActualText\s*<([0-9a-fA-F]*)>\s*', props)
    assert match, 'invalid replacement-text properties'
    value = bytes.fromhex(match[1])
    assert value.startswith(b'\xfe\xff') and len(value) % 2 == 0, 'invalid replacement-text encoding'
    value[2:].decode('utf-16-be', errors='strict')


def validate_shared_paint(data, objs, obj):
    """Follow Form occurrences with inherited paint ownership, including sh.

    A shared graphic is marked by its caller. It cannot cache occurrence MCIDs;
    genuinely tagged opacity Forms instead retain their independent scopes.
    """
    def resolve(value):
        if isinstance(value, str) and value.endswith(' R'):
            entry = objs['obj:' + value]
            return entry['stream']['dict'] if 'stream' in entry else entry['value']
        return value
    tokens = re.compile(r'(/\w+)\s*<<(.*?)>>\s*BDC|(/\w+)\s+BMC|\bEMC\b|(?P<pattern>/[^\s/<>\[\]()]+)\s+(?:scn|SCN)\b|(?P<name>/[^\s/<>\[\]()]+)\s+Do\b|\b(?P<draw>TJ|Tj|Do|f\*?|S|sh)\b', re.S)
    occurrences = 0
    mask_seen = set()
    def walk(ref, resources, inherited=None, active=(), mask=False):
        nonlocal occurrences
        assert ref not in active and len(active) < 256, 'recursive Form graph'
        entry = objs['obj:' + ref]['stream']
        d = entry['dict']
        resources = resolve(d.get('/Resources', resources)) or {}
        content = base64.b64decode(entry['data']).decode('latin1')
        scoped = '/StructParents' in d
        if d.get('/Subtype') == '/Form' and not scoped:
            assert not re.search(r'/MCID\b', content), 'shared Form caches occurrence MCIDs'
        if mask:
            assert not scoped, 'soft mask cannot own semantic content'
        states = resolve(resources.get('/ExtGState', {}))
        for state in states.values():
            state = resolve(state)
            smask = resolve(state.get('/SMask', {}))
            if isinstance(smask, dict) and '/G' in smask and smask['/G'] not in mask_seen:
                mask_seen.add(smask['/G'])
                walk(smask['/G'], {}, 'artifact', active + (ref,), True)
        stack = [] if inherited is None or scoped else [inherited]
        base = len(stack)
        for token in tokens.finditer(content):
            if token.group(1):
                if token.group(1) == '/Span' and '/MCID' not in token.group(2):
                    replacement_text(token.group(2))
                    assert stack, 'replacement text without paint owner'
                    stack.append(stack[-1])
                else:
                    stack.append('artifact' if token.group(1) == '/Artifact' else 'content')
            elif token.group(3):
                assert token.group(3) == '/Artifact', 'unknown unstructured paint mark'
                stack.append('artifact')
            elif token[0] == 'EMC':
                assert len(stack) > base, 'Form closes a caller paint mark'
                stack.pop()
            elif token.group('pattern'):
                patterns = resolve(resources.get('/Pattern', {}))
                name = token.group('pattern')
                assert name in patterns, 'unresolved Pattern ' + name
                pattern = patterns[name]
                pd = resolve(pattern)
                if pd.get('/PatternType') == 1:
                    assert stack, 'unclassified tiling Pattern occurrence'
                    walk(pattern, resources, stack[-1], active + (ref,), mask)
            elif token.group('name'):
                name = token.group('name')
                xobjects = resolve(resources.get('/XObject', {}))
                assert name in xobjects, 'unresolved XObject ' + name
                target = xobjects[name]
                target_dict = objs['obj:' + target]['stream']['dict']
                independent = '/StructParents' in target_dict
                assert stack or independent, 'unclassified shared Form/image occurrence'
                if target_dict.get('/Subtype') == '/Form':
                    if not independent:
                        occurrences += 1
                        assert stack.count('content') <= 1, 'multiple semantic owners for one Form occurrence'
                    walk(target, resources, stack[-1] if stack else None, active + (ref,), mask)
            else:
                assert token.group('draw') != 'Do', 'Do without an XObject name'
                assert stack, 'unclassified drawing operator ' + token[0]
        assert len(stack) == base, 'unclosed paint mark in Form graph'
    for entry in objs.values():
        if 'stream' in entry:
            d = entry['stream']['dict']
            if d.get('/Subtype') == '/Form' and '/StructParents' not in d:
                content = base64.b64decode(entry['stream']['data'])
                assert not re.search(rb'/MCID\b', content), 'shared Form caches occurrence MCIDs'
    for page in data['pages']:
        pd = obj(page['object'])
        walk(pd['/Contents'], resolve(pd.get('/Resources', {})))
    return occurrences

def validate_profile(raw, data, catalog, objs, obj, required=False):
    import datetime
    import xml.etree.ElementTree as ET
    metadata = catalog.get('/Metadata')
    if metadata is None:
        assert not required, 'profile metadata missing'
        return
    stream = objs['obj:' + metadata]['stream']
    assert stream['dict']['/Type'] == '/Metadata' and stream['dict']['/Subtype'] == '/XML'
    packet = base64.b64decode(stream['data'])
    xml = ET.fromstring(packet)
    ns = {'dc':'http://purl.org/dc/elements/1.1/', 'rdf':'http://www.w3.org/1999/02/22-rdf-syntax-ns#',
          'xmp':'http://ns.adobe.com/xap/1.0/', 'a':'http://www.aiim.org/pdfa/ns/id/',
          'ua':'http://www.aiim.org/pdfua/ns/id/', 'schema':'http://www.aiim.org/pdfa/ns/schema#'}
    def text(path):
        e = xml.find('.//' + path, ns)
        return None if e is None else (e.text or '')
    def string(value):
        assert value.startswith('u:'), 'metadata must be Unicode text'
        return value[2:]
    title = text('dc:title/rdf:Alt/rdf:li')
    creator = text('dc:creator/rdf:Seq/rdf:li')
    language = text('dc:language/rdf:Bag/rdf:li')
    assert title is not None and creator is not None and language is not None, 'Dublin Core metadata'
    info = obj(objs['trailer']['value']['/Info'])
    assert string(info['/Title']) == title, 'Info Title disagrees with XMP'
    assert string(info['/Author']) == creator, 'Info Author disagrees with XMP'
    for key, path in [('/CreationDate','xmp:CreateDate'),('/ModDate','xmp:ModifyDate')]:
        date = text(path)
        assert (date is None) == (key not in info), 'date presence disagrees with Info'
        if date is not None:
            parsed = datetime.datetime.strptime(date, '%Y-%m-%dT%H:%M:%SZ')
            assert string(info[key]) == f'D:{parsed.year:04d}{parsed.month:02d}{parsed.day:02d}{parsed.hour:02d}{parsed.minute:02d}{parsed.second:02d}Z', 'Info date disagrees with XMP'
    if language:
        assert string(catalog['/Lang']) == language, 'catalog language disagrees with XMP'
    part = int(text('a:part') or 0)
    level = text('a:conformance')
    ua = int(text('ua:part') or 0)
    assert part in (0,1,2,3) and ua in (0,1) and (part or ua), 'supported profile claim'
    if part:
        assert level in ({'A','B'} if part == 1 else {'A','B','U'}), 'PDF/A conformance level'
    if ua or level == 'A':
        assert language and catalog['/MarkInfo']['/Marked'] and '/StructTreeRoot' in catalog
    if ua and part:
        assert text('schema:namespaceURI') == ns['ua'], 'PDF/A extension schema for PDF/UA identification'
    if ua:
        assert title.strip() and catalog['/ViewerPreferences']['/DisplayDocTitle'] is True
        for page in data['pages']:
            assert obj(page['object']).get('/Tabs') == '/S', 'PDF/UA annotation tab order'
    trailer = objs['trailer']['value']
    assert '/Encrypt' not in trailer, 'encrypted profile PDF'
    if part:
        assert len(trailer['/ID']) == 2, 'PDF/A file identifiers'
        intents = catalog['/OutputIntents']
        assert len(intents) == 1
        intent = obj(intents[0])
        assert intent['/Type'] == '/OutputIntent' and intent['/S'] == '/GTS_PDFA1'
        icc = objs['obj:' + intent['/DestOutputProfile']]['stream']
        profile = base64.b64decode(icc['data'])
        assert icc['dict']['/N'] == 3 and len(profile) >= 132
        assert int.from_bytes(profile[:4], 'big') == len(profile), 'ICC declared length'
        assert profile[36:40] == b'acsp' and profile[16:20] == b'RGB ' and profile[20:24] == b'XYZ ', 'ICC signature/spaces'
        assert profile[8] == 2 and profile[12:16] == b'mntr', 'ICC v2 display profile'
        count = int.from_bytes(profile[128:132], 'big')
        tags = set()
        for i in range(count):
            at = 132+12*i
            tags.add(profile[at:at+4])
            start = int.from_bytes(profile[at+4:at+8], 'big')
            size = int.from_bytes(profile[at+8:at+12], 'big')
            assert 132+count*12 <= start and start+size <= len(profile), 'ICC tag bounds'
        assert {b'wtpt',b'rXYZ',b'gXYZ',b'bXYZ',b'rTRC',b'gTRC',b'bTRC',b'desc',b'cprt'} <= tags
    unicode_maps = {}
    for key, value in objs.items():
        if key == 'trailer': continue
        d = value.get('value', value.get('stream', {}).get('dict', {}))
        if not isinstance(d, dict): continue
        if part:
            assert d.get('/S') != '/JavaScript' and '/JavaScript' not in d, 'PDF/A JavaScript'
            assert d.get('/Interpolate') is not True, 'PDF/A image interpolation'
            filters = d.get('/Filter', [])
            if not isinstance(filters, list): filters = [filters]
            assert '/LZWDecode' not in filters, 'PDF/A LZW'
            if 'stream' in value: assert '/F' not in d, 'external stream'
            cs = d.get('/ColorSpace', [])
            assert cs != '/DeviceCMYK' and '/DeviceCMYK' not in (cs if isinstance(cs, list) else []), 'sRGB intent with CMYK'
            if d.get('/Type') == '/Annot':
                flags = d.get('/F', 0)
                assert flags & 4 and not flags & (1|2|32), 'PDF/A annotation flags'
            if part == 1:
                assert raw[:8] in (b'%PDF-1.0',b'%PDF-1.1',b'%PDF-1.2',b'%PDF-1.3',b'%PDF-1.4'), 'PDF/A-1 version'
                assert d.get('/Type') not in ('/ObjStm','/XRef','/OCG','/EmbeddedFile')
                assert '/JPXDecode' not in filters
                assert d.get('/CA',1) == 1 and d.get('/ca',1) == 1 and d.get('/SMask','/None') == '/None', 'PDF/A-1 transparency'
                assert d.get('/S') != '/Transparency' and d.get('/Group',{}).get('/S') != '/Transparency'
        if d.get('/Type') == '/Font':
            descendants = d.get('/DescendantFonts', [])
            if descendants:
                if ua or level in ('A','U'):
                    cmap = objs['obj:' + d['/ToUnicode']]['stream']
                    decoded = base64.b64decode(cmap['data'])
                    mapped = set()
                    for block in re.findall(rb'beginbfchar(.*?)endbfchar', decoded, re.S):
                        for source, target in re.findall(rb'<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>', block):
                            text_value = bytes.fromhex(target.decode()).decode('utf-16-be')
                            assert text_value and all(ord(c) > 0 for c in text_value), 'invalid Unicode mapping'
                            mapped.add(int(source, 16))
                    assert mapped, 'font Unicode map'
                    unicode_maps[key[4:]] = mapped
            else:
                descriptor = obj(d['/FontDescriptor'])
                if part == 1 and d.get('/Subtype') in ('/CIDFontType0','/CIDFontType2'):
                    assert '/CIDSet' in descriptor, 'PDF/A-1 CIDSet inventory'
                font = next((descriptor[k] for k in ('/FontFile','/FontFile2','/FontFile3') if k in descriptor), None)
                assert font and base64.b64decode(objs['obj:' + font]['stream']['data']), 'font not embedded'
    if ua or level in ('A','U'):
        def dictionary(value):
            return obj(value) if isinstance(value, str) else value
        def check_text(stream_ref, resources):
            fonts = dictionary(dictionary(resources).get('/Font', {}))
            content = base64.b64decode(objs['obj:' + stream_ref]['stream']['data'])
            current = None
            tokens = re.finditer(rb'/([^\s/<>\[\]()]+)\s+[-0-9.]+\s+Tf\b|(?P<show>\[[^\]]*\]\s*TJ|<[0-9A-Fa-f]+>\s*Tj)', content)
            for token in tokens:
                if token.group(1):
                    current = fonts['/' + token.group(1).decode('ascii')]
                else:
                    assert current in unicode_maps, 'drawing without a Unicode font'
                    for run in re.findall(rb'<([0-9A-Fa-f]+)>', token.group('show')):
                        assert len(run) % 4 == 0, 'Identity font uses two-byte CIDs'
                        assert all(int(run[i:i+4], 16) in unicode_maps[current]
                                   for i in range(0, len(run), 4)), 'drawn glyph without Unicode mapping'
        for page in data['pages']:
            page_dict = obj(page['object'])
            streams = page_dict['/Contents']
            if not isinstance(streams, list): streams = [streams]
            for stream_ref in streams:
                check_text(stream_ref, page_dict['/Resources'])
        for ref, value in objs.items():
            stream_dict = value.get('stream', {}).get('dict', {})
            if stream_dict.get('/Subtype') == '/Form':
                check_text(ref[4:], stream_dict.get('/Resources', {}))
    print(f'  ok profile: PDF/A-{part}{level or ""}, PDF/UA-{ua}, XMP/Info/ICC/fonts/rules')


def validate(path, complete=False, fixture=False, structure=False, profile=False, table_fixture=None):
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
    validate_profile(raw, data, catalog, objs, obj, profile)
    if '/StructTreeRoot' not in catalog:
        assert profile and '/Metadata' in catalog, 'expected structure or profile'
        return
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
        if el['/S'] in ('/TH', '/TD') and '/A' in el:
            a = el['/A']
            assert a.get('/O') == '/Table', 'table attribute owner'
            assert a.get('/RowSpan', 0) >= 1 and a.get('/ColSpan', 0) >= 1, 'effective table spans'
            if el['/S'] == '/TH':
                assert a.get('/Scope') in ('/Row', '/Column', '/Both'), 'header scope'
            else:
                assert '/Scope' not in a, 'data cell has header scope'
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
    if table_fixture:
        roles = [e['/S'] for e in elements]
        for role in ('/Table', '/THead', '/TBody', '/TFoot', '/Caption'):
            assert roles.count(role) == 1, 'one logical table group: ' + role
        assert roles.count('/TR') == (40 if table_fixture == 'invoice' else 154), 'logical row count'
        headers = [e['/A'] for e in elements if e['/S'] == '/TH']
        assert len(headers) == 8, 'five column headings and three totals headings'
        assert sum(a['/Scope'] == '/Column' for a in headers) == 5, 'column header scope'
        assert sum(a['/Scope'] == '/Row' and a['/ColSpan'] == 4 for a in headers) == 3, 'totals header spans'
        if table_fixture == 'invoice':
            assert any(e.get('/A', {}).get('/RowSpan') == 2 for e in elements), 'effective rowspan'
        group_pages = {'/THead': set(), '/TFoot': set()}
        for owner, role, page in refs.values():
            while owner != rootref:
                ancestor = obj(owner)
                if ancestor['/S'] in group_pages:
                    group_pages[ancestor['/S']].add(page)
                owner = ancestor['/P']
        assert all(len(pages) == 1 for pages in group_pages.values()), 'repeated group entered logical content on multiple pages'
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
        tokens = re.finditer(r'(/\w+)\s*<<(.*?)>>\s*BDC|(/\w+)\s+BMC|\bEMC\b|\b(?:TJ|Tj|Do|f\*?|S|sh)\b', content, re.S)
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
                elif role == '/Span' and '/MCID' not in props:
                    replacement_text(props)
                    assert stack, 'replacement text without paint owner'
                    stack.append(stack[-1])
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
    if complete or structure:
        shared = validate_shared_paint(data, objs, obj)
        print(f'  ok shared paint: {shared} Form occurrences, no cached MCIDs: {path}')
    print(f'  ok tagged: {len(seen)} elements, {len(marks)} MCIDs, {artifacts} artifacts, {len(annotations)} OBJRs: {path}')


if __name__ == '__main__':
    complete = '--complete' in sys.argv
    fixture = '--fixture' in sys.argv
    structure = '--structure' in sys.argv
    for path in sys.argv[1:]:
        if not path.startswith('--'):
            validate(path, complete, fixture, structure, '--profile' in sys.argv,
                     'invoice' if '--table-invoice' in sys.argv else 'report' if '--table-report' in sys.argv else None)
