#!/usr/bin/env python3
"""A PDF/X checklist: does a file meet the rules nome's writer claims for
PDF/X-1a:2003, PDF/X-3:2003 or PDF/X-4 (ISO 15930-4, -6, -7)?

    python3 kin/scripts/pdfxcheck.py FILE.pdf X     (X is 1a, 3 or 4)

veraPDF validates PDF/A and PDF/UA but not PDF/X (it has no PDF/X profile),
and no free PDF/X validator exists to pin, so `bb engine` runs this: qpdf
reads the file (`--json`, and `--filtered-stream-data` for content), and the
rules below are read off the object tree. It checks what nome's writer
claims, and says so -- it is not a certification (SPEC "CMYK and PDF/X").

Prints `ok` or one line a failed rule and exits 1.
"""
import json
import re
import subprocess
import sys


def qpdf(*args):
    return subprocess.run(['qpdf'] + list(args), capture_output=True, check=False)


def main():
    path, x = sys.argv[1], sys.argv[2]
    fails = []
    head = open(path, 'rb').read(9).decode('latin1')
    limit = {'1a': '1.4', '3': '1.4', '4': '1.6'}[x]
    m = re.match(r'%PDF-(\d\.\d)', head)
    if not m or m.group(1) > limit:
        fails.append('header %r is past PDF %s' % (head, limit))
    raw = open(path, 'rb').read()
    if x in ('1a', '3') and (b'/ObjStm' in raw or b'/XRef' in raw):
        fails.append('PDF 1.4 has no object or cross-reference stream')
    js = qpdf('--json=2', '--json-stream-data=none', path)
    if js.returncode not in (0, 3):
        print('FAIL qpdf cannot read %s' % path)
        sys.exit(1)
    doc = json.loads(js.stdout)
    objs = {k[4:]: v for k, v in doc['qpdf'][1].items() if k.startswith('obj:')}

    def val(ref):
        o = objs.get(ref.replace('obj:', '') if isinstance(ref, str) else '', {})
        if 'value' in o:
            return o['value']
        if 'stream' in o:
            return o['stream']['dict']
        return o

    def deref(v):
        if isinstance(v, str) and v.endswith(' R'):
            return val(v)
        return v
    trailer = doc['qpdf'][1].get('trailer', {}).get('value', {})
    root = deref(trailer.get('/Root'))
    info = deref(trailer.get('/Info', '')) or {}
    if '/Encrypt' in trailer:
        fails.append('encrypted')
    for key in ('/AcroForm',):
        if key in root:
            fails.append('catalog has %s' % key)
    names = deref(root.get('/Names', {})) or {}
    if '/EmbeddedFiles' in names:
        fails.append('embedded files')
    intents = [deref(i) for i in deref(root.get('/OutputIntents', [])) or []]
    px = [i for i in intents if i.get('/S') == '/GTS_PDFX']
    if len(px) != 1:
        fails.append('one /GTS_PDFX output intent, found %d' % len(px))
    else:
        prof = deref(px[0].get('/DestOutputProfile', ''))
        if not prof or prof.get('/N') != 4:
            fails.append('the output intent has no four-component DestOutputProfile')
        if not px[0].get('/OutputConditionIdentifier'):
            fails.append('no OutputConditionIdentifier')
    want = {'1a': 'PDF/X-1a:2003', '3': 'PDF/X-3:2003', '4': 'PDF/X-4'}[x]
    if x != '4' and info.get('/GTS_PDFXVersion') != 'u:' + want:
        fails.append('Info GTS_PDFXVersion is %r' % info.get('/GTS_PDFXVersion'))
    if x == '1a' and info.get('/GTS_PDFXConformance') != 'u:' + want:
        fails.append('Info GTS_PDFXConformance is %r' % info.get('/GTS_PDFXConformance'))
    if info.get('/Trapped') not in ('/True', '/False'):
        fails.append('Info Trapped is %r' % info.get('/Trapped'))
    for key in ('/CreationDate', '/ModDate'):
        if key not in info:
            fails.append('Info has no %s' % key)
    meta = root.get('/Metadata')
    xmp = b''
    if meta:
        xmp = qpdf('--show-object=' + meta.split()[0], '--filtered-stream-data', path).stdout
    tag = (b'<pdfxid:GTS_PDFXVersion>PDF/X-4<' if x == '4'
           else b'<pdfx:GTS_PDFXVersion>' + want.encode() + b'<')
    if tag not in xmp:
        fails.append('XMP lacks %s' % tag.decode())
    if x == '4':
        for t in (b'<xmpMM:DocumentID>', b'<xmpMM:VersionID>', b'<xmpMM:RenditionClass>', b'<pdf:Trapped>'):
            if t not in xmp:
                fails.append('XMP lacks %s' % t.decode())
    # pages: TrimBox inside MediaBox, no annotation but PrinterMark/TrapNet
    pages = [v.get('value', {}) for v in objs.values() if v.get('value', {}).get('/Type') == '/Page']
    for p in pages:
        mb, tb = p.get('/MediaBox'), p.get('/TrimBox') or p.get('/ArtBox')
        if not tb:
            fails.append('a page has no TrimBox or ArtBox')
        elif mb and (tb[0] < mb[0] or tb[1] < mb[1] or tb[2] > mb[2] or tb[3] > mb[3]):
            fails.append('a TrimBox outside its MediaBox')
        for a in deref(p.get('/Annots', [])) or []:
            if deref(a).get('/Subtype') not in ('/PrinterMark', '/TrapNet'):
                fails.append('an annotation (%s) on a page' % deref(a).get('/Subtype'))
    # fonts embedded
    for v in objs.values():
        d = v.get('value') or (v.get('stream') or {}).get('dict') or {}
        if not isinstance(d, dict):
            continue
        if d.get('/Type') == '/FontDescriptor' and not any(k in d for k in ('/FontFile', '/FontFile2', '/FontFile3')):
            fails.append('a font is not embedded')
        if d.get('/Interpolate') is True:
            fails.append('an image is interpolated')
        flt = d.get('/Filter')
        if x != '4' and (flt == '/JPXDecode' or (isinstance(flt, list) and '/JPXDecode' in flt)):
            fails.append('JPXDecode in PDF 1.4')
        if x != '4':
            if d.get('/S') == '/Transparency' or (d.get('/SMask') not in (None, '/None')):
                fails.append('transparency')
            for k in ('/CA', '/ca'):
                if k in d and d[k] != 1:
                    fails.append('transparency (%s %s)' % (k, d[k]))
            if d.get('/BM') not in (None, '/Normal', '/Compatible'):
                fails.append('a blend mode')
    # colour: names anywhere in the object tree, operators in content
    text = json.dumps(doc)
    bad = ['/DeviceRGB', '/CalRGB'] + (['/ICCBased', '/Lab', '/CalGray'] if x == '1a' else [])
    for v in objs.values():
        d = v.get('value') or (v.get('stream') or {}).get('dict') or {}
        if isinstance(d, dict) and '/Alternate' in d:
            continue  # an ICC profile stream's alternate is not a use of it
        s = json.dumps(d)
        for b in bad:
            if re.search(re.escape(b) + r'(?![A-Za-z0-9])', s):
                fails.append('%s in %s' % (b, s[:80]))
    content = []
    for k, v in objs.items():
        if 'stream' not in v:
            continue
        d = v['stream']['dict']
        if d.get('/Type') == '/XObject' and d.get('/Subtype') != '/Form':
            continue
        if any(t in d for t in ('/Length1', '/Subtype', '/N', '/ShadingType')) and d.get('/Subtype') != '/Form':
            continue
        if d.get('/Type') in ('/Metadata', '/XRef', '/ObjStm', '/EmbeddedFile'):
            continue
        content.append(k.split()[0])
    for n in content:
        data = qpdf('--show-object=' + n, '--filtered-stream-data', path).stdout
        data = re.sub(rb'\((?:\\.|[^\\)])*\)', b'()', data)
        if re.search(rb'(?<![A-Za-z])(rg|RG)(?![A-Za-z])', data):
            fails.append('an RGB operator in object %s' % n)
    if fails:
        print('FAIL ' + '; '.join(sorted(set(fails))[:4]))
        sys.exit(1)
    print('ok')


if __name__ == '__main__':
    main()
