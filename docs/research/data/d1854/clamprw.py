import re, sys
# clamprw.py FILE...: direct cells-at/cells-set of the four clamp fields -> td-cold-get/put (D1854)
F = r'\((?:bm-min-inline-size|bm-max-inline-size|bm-min-block|bm-max-block)\)'
X = r'(?:[a-z0-9-]+|\(\* [a-z0-9-]+ \((?:bm-stride|td-model-stride)\)\)|\(\* \([^()]*\) \((?:bm-stride|td-model-stride)\)\))'
rd = re.compile(r'\(cells-at ([a-z0-9-]+) \(\+ (' + X + r') (' + F + r')\)\)')
wr = re.compile(r'\(cells-set ([a-z0-9-]+) \(\+ (' + X + r') (' + F + r')\)')
for fn in sys.argv[1:]:
    s = open(fn).read()
    n1 = len(rd.findall(s)); s = rd.sub(r'(td-cold-get \1 \2 \3)', s)
    n2 = len(wr.findall(s)); s = wr.sub(r'(td-cold-put \1 \2 \3', s)
    if n1 or n2:
        open(fn, 'w').write(s); print(fn, 'reads', n1, 'writes', n2)
