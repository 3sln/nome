"""Compare nome's registered hyphenation with libhyphen's `example -d`.

    python3 -I compare.py [id...]

For each dictionary (default: every catalogue candidate), build a word list
from its own patterns (letters of each pattern, and random joins of two or
three), run libhyphen's example on the .dic (a .tex is converted to a .dic
from its \\patterns block, macros expanded, its typesetting minima as
LEFT/RIGHTHYPHENMIN), run nome's harness on the same file as registered, and
count the words whose hyphenation differs.
"""
import random, re, subprocess, sys, tempfile, unicodedata
from pathlib import Path

W = Path(__file__).resolve().parents[5]
C = W / '.cache/resources-catalogue'
H = W / '.cache/hreg2'
EXAMPLE = H / 'bin/example'
REGALL = H / 'regall'
OUT = H / 'compare'
OUT.mkdir(exist_ok=True)


def tex_to_dic(text):
    text = re.sub(r'%[^\n]*', '', text)
    macros = {}
    for m in re.finditer(r'\\e?def\\([A-Za-z]+)(#1)?\{((?:[^{}]|\{[^{}]*\})*)\}', text):
        macros[m.group(1)] = m.group(3)
    i = text.index('\\patterns')
    j = text.index('{', i)
    depth, k = 0, j
    while True:
        if text[k] == '{': depth += 1
        if text[k] == '}':
            depth -= 1
            if depth == 0: break
        k += 1
    block = text[j + 1:k]

    def expand(s, d=0):
        def one(m):
            body = macros[m.group(1)]
            return expand(body.replace('#1', m.group(2)), d + 1)
        return re.sub(r'\\([A-Za-z]+)\{([^{}]*)\}', one, s)
    block = expand(block)
    assert '\\' not in block, block[:200]
    mins = re.search(r'typesetting:\s*\n%\s*left:\s*(\d+)\s*\n%\s*right:\s*(\d+)', open_header)
    lines = ['UTF-8']
    if mins:
        lines += [f'LEFTHYPHENMIN {mins.group(1)}', f'RIGHTHYPHENMIN {mins.group(2)}']
    lines += block.split()
    exceptions = []
    hi = text.find('\\hyphenation')
    if hi >= 0:
        hj = text.index('{', hi); hk = text.index('}', hj)
        exceptions = [w.replace('-', '') for w in text[hj + 1:hk].split()]
    return '\n'.join(lines) + '\n', exceptions


KEYS = re.compile(rb'(LEFTHYPHENMIN|RIGHTHYPHENMIN|COMPOUNDLEFTHYPHENMIN|COMPOUNDRIGHTHYPHENMIN|NOHYPHEN)')


def preprocess(raw, name):
    """libhyphen wants substrings.pl's union of embedded patterns; do it per level."""
    lines = raw.split(b'\n')
    enc = lines[0].strip()
    keys, levels, level = [], [[], []], 0
    for l in lines[1:]:
        t = l.strip()
        if not t or t[:1] in (b'%', b'#'):
            continue
        if t.startswith(b'NEXTLEVEL'):
            level = 1
            continue
        if KEYS.match(t):
            if level == 0: keys.append(t)
            continue
        levels[level].append(t.split()[0] if b'/' not in t else t)
    out = [enc] + keys
    for k, pats in enumerate(levels):
        if k == 1 and not pats:
            break
        if k == 1:
            out.append(b'NEXTLEVEL')
        src = OUT / f'{name}.l{k}.in'; dst = OUT / f'{name}.l{k}.out'
        src.write_bytes(b'\n'.join(pats) + b'\n')
        subprocess.run(['perl', str(H / 'libhyphen/substrings.pl'), str(src), str(dst), enc.decode()],
                       capture_output=True, check=True)
        out += dst.read_bytes().split(b'\n')[1:]
    f = OUT / f'{name}.processed.dic'
    f.write_bytes(b'\n'.join(x for x in out if x.strip()) + b'\n')
    return f


def letters_of(pattern):
    p = pattern.split('/')[0]
    return re.sub(r'[0-9.]', '', p)


def words_for(patterns, seed, two_level):
    rnd = random.Random(seed)
    base = [letters_of(p) for p in patterns]
    base = [b for b in base if b]
    words = set(b for b in base if len(b) >= 3)
    for _ in range(min(20000, max(4 * len(base), 6000))):
        k = rnd.choice((2, 3, 4, 5, 6))
        words.add(''.join(rnd.choice(base) for _ in range(k)))
    out = []
    for w in sorted(words):
        if any(c in w for c in "-–") or (not two_level and any(c in w for c in "'’")):
            continue
        if any(unicodedata.category(c)[0] in 'CZ' and c not in '\u200c\u200d' for c in w):
            continue
        if any('\ufb00' <= c <= '\ufb06' for c in w):
            continue
        out.append(w)
    return out[:30000]


def run(ident):
    global open_header
    kind, name = ident.split('/', 1)
    if kind == 'hyph-utf8':
        src = C / 'hyph-utf8' / f'hyph-{name}.tex'
        text = src.read_text()
        open_header = text
        dic, exceptions = tex_to_dic(text)
        enc = 'utf-8'
        fmt = 'tex'
        dicfile = OUT / f'{name}.dic'
        dicfile.write_text(dic)
        dicfile = preprocess(dicfile.read_bytes(), name)
        pats = dic.split('\n')[1:]
        two = False
    else:
        src = next((C / 'libreoffice').glob(f'*hyph_{name}.dic'))
        raw = src.read_bytes()
        cs = raw.split(b'\n', 1)[0].strip().decode('ascii')
        enc = {'microsoft-cp1251': 'cp1251'}.get(cs, cs.replace('ISO8859', 'iso8859'))
        text = raw.decode(enc)
        dicfile = preprocess(raw, name)
        fmt = 'dic'
        exceptions = []
        lines = text.split('\n')[1:]
        two = any(l.strip() == 'NEXTLEVEL' for l in lines)
        pats = [l.strip().split()[0] for l in lines if l.strip() and not l.startswith(('%', '#'))
                and not re.match(r'(LEFT|RIGHT|COMPOUND|NOHYPHEN|NEXTLEVEL)', l)]
    words = [w.lower() for w in words_for(pats, 1, two)]
    words = [w for w in words if w not in set(exceptions)]
    enc_words = []
    for w in words:
        try:
            w.encode(enc)
            enc_words.append(w)
        except UnicodeEncodeError:
            pass
    words = enc_words
    with tempfile.NamedTemporaryFile('wb', delete=False, dir=OUT) as f:
        f.write(('\n'.join(words) + '\n').encode(enc))
        wl = f.name
    p = subprocess.run([str(EXAMPLE), '-d', str(dicfile), wl], capture_output=True)
    ref = {}
    lines = p.stdout.decode(enc, 'replace').split('\n')
    k = 0
    for line in lines:
        if line.startswith(' - ') or not line:
            continue
        if k < len(words):
            ref[words[k]] = line
        k += 1
    q = subprocess.run([str(REGALL), '-words', 'xx', f'{src}:{fmt}'], input=('\n'.join(words) + '\n').encode(),
                       capture_output=True)
    if q.returncode != 0:
        print(f'{ident}: nome refused: {q.stdout.decode()[:300]}')
        return
    got = {}
    for line in q.stdout.decode().split('\n'):
        if '\t' in line:
            a, b = line.split('\t', 1)
            got[a] = b
    diff = [w for w in words if ref.get(w) != got.get(w)]
    breaks = sum(got.get(w, '').count('=') for w in words)
    print(f'{ident}: {len(words)} words, {breaks} breaks, {len(diff)} differ'
          + (''.join(f'\n    {w}: libhyphen {ref.get(w)} nome {got.get(w)}' for w in diff[:6])))
    (OUT / f'{name}.diff').write_text('\n'.join(f'{w}\t{ref.get(w)}\t{got.get(w)}' for w in diff))


open_header = ''
for ident in sys.argv[1:]:
    run(ident)
