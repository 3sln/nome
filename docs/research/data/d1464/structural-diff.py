#!/usr/bin/env python3
"""D1464 structural diff: before/after PDFs of the HTML UA body margin.

usage: bodydiff.py BEFORE_DIR AFTER_DIR OUT.json

For every NAME.pdf present in both dirs:
  - page counts (pdfinfo)
  - words with boxes per page (pdftotext -bbox), the document's word sequence
    compared whole (same words in the same order = no content lost or added)
  - each word's (dx, dy) in points between before and after (y down)
  - the qpdf-decompressed object census: counts of /Type values, fonts by
    BaseFont, image XObjects by size -- so a change that is not geometry
    (a different font, image, colour space) shows as a census difference
Classes:
  translate8   every word moved by the same (dx, dy), dx and dy each 0 or 6pt
               (8px), same page for each word
  translate    every word moved by one common vector (other than above)
  reflow       same word sequence and census, positions vary (narrower
               measure by 16px, or the 8px pushes content across pages)
  content      word sequence or census differs -> needs a look
"""
import json, re, subprocess, sys, html
from collections import Counter
from pathlib import Path


def words(pdf):
    out = subprocess.run(['pdftotext', '-bbox', str(pdf), '-'], capture_output=True, timeout=300).stdout.decode('utf-8', 'replace')
    page = -1
    res = []
    for line in out.splitlines():
        if '<page ' in line:
            page += 1
            continue
        m = re.search(r'<word xMin="([-0-9.]+)" yMin="([-0-9.]+)" xMax="([-0-9.]+)" yMax="([-0-9.]+)">(.*)</word>', line)
        if m:
            res.append((page, float(m.group(1)), float(m.group(2)), html.unescape(m.group(5))))
    return res, page + 1


def census(pdf):
    raw = subprocess.run(['qpdf', '--qdf', '--object-streams=disable', '--stream-data=uncompress', str(pdf), '-'],
                         capture_output=True, timeout=300).stdout
    c = Counter()
    for m in re.finditer(rb'/Type\s*/(\w+)', raw):
        c['Type/' + m.group(1).decode()] += 1
    for m in re.finditer(rb'/BaseFont\s*/([\w+-]+)', raw):
        c['BaseFont/' + re.sub(r'^[A-Z]{6}\+', '', m.group(1).decode())] += 1
    for m in re.finditer(rb'/Subtype\s*/Image[^>]*?/Width\s+(\d+)[^>]*?/Height\s+(\d+)', raw):
        c['Image/%sx%s' % (m.group(1).decode(), m.group(2).decode())] += 1
    c.pop('Type/Page', None); c.pop('Type/Pages', None)
    c.pop('Type/Annot', None)  # link annotations follow pages
    return c


def main():
    before, after, out = Path(sys.argv[1]), Path(sys.argv[2]), Path(sys.argv[3])
    rows = []
    for b in sorted(before.rglob('*.pdf')):
        rel = b.relative_to(before)
        a = after / rel
        if not a.exists():
            continue
        try:
            wb, pb = words(b)
            wa, pa = words(a)
            cb, ca = census(b), census(a)
        except Exception as e:  # timeouts on huge books
            rows.append({'doc': str(rel), 'class': 'error', 'error': str(e)[:200]})
            continue
        seq_same = [w[3] for w in wb] == [w[3] for w in wa]
        census_diff = {k: (cb.get(k, 0), ca.get(k, 0)) for k in set(cb) | set(ca) if cb.get(k, 0) != ca.get(k, 0)}
        vec = Counter()
        same_page = True
        if seq_same:
            for x, y in zip(wb, wa):
                vec[(round(y[1] - x[1], 2), round(y[2] - x[2], 2))] += 1
                if x[0] != y[0]:
                    same_page = False
        cb_ = ''.join(w[3] for w in wb); ca_ = ''.join(w[3] for w in wa)
        mb, ma = Counter(cb_), Counter(ca_)
        lost = sum((mb - ma).values()); gained = sum((ma - mb).values())
        if census_diff:
            cls = 'content'
        elif not seq_same and cb_ == ca_:
            cls = 'reflow'            # same characters in the same order; words re-split at line ends
        elif not seq_same and mb == ma:
            cls = 'reflow-reorder'    # same characters; pdftotext reading order differs
        elif not seq_same and gained == 0:
            cls = 'clipped'           # only characters lost: text past a clip/page edge
        elif not seq_same:
            cls = 'content'
        elif len(vec) <= 1 and same_page:
            v = next(iter(vec)) if vec else (0, 0)
            cls = 'translate8' if v[0] in (0, 6.0) and v[1] in (0, 6.0) else (
                'translate8-collapsed' if v[0] in (0, 6.0) and 0 <= v[1] < 6.0 else 'translate')
        else:
            cls = 'reflow'
        row = {'doc': str(rel), 'class': cls, 'pages_before': pb, 'pages_after': pa,
               'words': len(wb), 'words_after': len(wa),
               'top_vectors': [[list(k), n] for k, n in vec.most_common(3)],
               'census_diff': census_diff}
        if not seq_same:
            sb, sa = [w[3] for w in wb], [w[3] for w in wa]
            i = next((i for i, (p, q) in enumerate(zip(sb, sa)) if p != q), min(len(sb), len(sa)))
            row['first_word_diff'] = [i, sb[i:i + 6], sa[i:i + 6]]
        row['chars_lost'] = lost; row['chars_gained'] = gained
        rows.append(row)
    summary = Counter(r['class'] for r in rows)
    pages = [r for r in rows if r.get('pages_before') != r.get('pages_after')]
    json.dump({'summary': summary, 'page_count_changes': [(r['doc'], r['pages_before'], r['pages_after']) for r in pages], 'rows': rows},
              open(out, 'w'), indent=1)
    print(dict(summary), 'page count changes:', len(pages))


main()
