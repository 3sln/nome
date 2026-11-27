#!/usr/bin/env python3
"""B15: registered hyphenation dictionaries in all four native hosts.

    python3 kin/scripts/hyphen-proof.py DRIVERS_DIR

DRIVERS_DIR holds `kin/scripts/driver build`'s binaries. Each host renders
test/hyphen/registered.html (Swedish, Hungarian, Turkish) with nome's built-in
dictionaries, then with the same three registered at run time from the
vendored sources they were generated from (NOME_HYPHENATION), and the PDFs
must be the same bytes in every host. Then: a different dictionary
registered for `en` (and for `sv`) overrides the built-in one; a language
with no built-in dictionary (Polish, a tiny synthetic `pat` dictionary)
hyphenates once registered; malformed dictionaries are refused at
registration with the reason, in every host.
"""
from pathlib import Path
import os
import subprocess
import sys
import tempfile

repo = Path(__file__).resolve().parents[2]
drivers = Path(sys.argv[1])
hyphen = repo / 'test/hyphen'
HOSTS = ['go', 'rust', 'java', 'csharp']
failed = []


def binary(host):
    return drivers / ('render-java' if host == 'java' else 'driver-' + host)


def render(host, spec, fixture):
    env = dict(os.environ, NOME_HYPHENATION=spec)
    out = subprocess.run([str(binary(host)), '--stage=render', '--base=https://hyphen.test/',
                          '--root=' + str(repo / 'test'), str(fixture)],
                         stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=600, env=env)
    if out.returncode != 0:
        return None, out.stderr.decode(errors='replace')
    numbers = list(map(int, out.stdout.split()))
    pdf = bytes(numbers[1:])
    assert numbers[0] == len(pdf), 'PDF framing'
    return pdf, ''


def check(name, ok, detail=''):
    if ok:
        print('  ok   ' + name)
    else:
        print('  FAIL ' + name + (': ' + detail if detail else ''))
        failed.append(name)


work = Path(tempfile.mkdtemp(prefix='nome-hyphen-proof.'))
fixture = hyphen / 'registered.html'
sources = ';'.join([f'sv=tex:{hyphen}/tex/hyph-sv.tex',
                    f'hu=dic:{hyphen}/libreoffice/hyph_hu_HU.dic',
                    f'tr=tex:{hyphen}/tex/hyph-tr.tex'])
# A deliberately different dictionary: a break after every vowel.
vowels = work / 'vowels.pat'
vowels.write_text('a1 e1 i1 o1 u1 y1 ä1 å1 ö1 á1 é1 ı1 ü1\n', encoding='utf-8')
# Polish has no built-in dictionary; a tiny synthetic one (patterns and, as
# a word with no digit, one exception) stands in for hyph-utf8's.
polish = work / 'pl.pat'
polish.write_text('a1 e1 i1 o1 u1 y1 ą1 ę1 ó1\nkon-stan-ty-no-pol-czy-ka-mi\n', encoding='utf-8')
other = work / 'other.html'
other.write_text('<!doctype html><meta charset="utf-8"><style>p{font:16px monospace;width:96px;'
                 'hyphens:auto}</style><p lang="en">hyphenation international</p>'
                 '<p lang="pl">konstantynopolczykami przedsiębiorstwo</p>', encoding='utf-8')
bad = {
    'empty pattern': ('tex', '\\patterns{ 5 }', 'a pattern has no letters'),
    'two digits': ('pat', 'a12b', 'two digits in a row'),
    'no block': ('tex', '% nothing here\n', 'no \\patterns{...} block'),
    'unclosed': ('tex', '\\patterns{ a1b ', 'no closing }'),
    # D1368 reads `$`, KOI8-R and a second level; these are what it still refuses.
    'bad character': ('pat', 'a1b\x07', 'cannot hold, U+0007'),
    'bad encoding': ('dic', 'EBCDIC-US\na1b\n', 'encoding nome does not read'),
    'a third level': ('dic', 'UTF-8\na1b\nNEXTLEVEL\nc1d\nNEXTLEVEL\ne1f\n', 'third level'),
    'letter-removing change': ('dic', 'UTF-8\nc1k/k=k,1,2\n', 'removes letters'),
    'unknown format': ('hyph', 'a1b', 'the format is not one nome reads'),
}
for name, (fmt, text, _) in bad.items():
    (work / (name.replace(' ', '-') + '.txt')).write_bytes(text.encode('utf-8'))
(work / 'not-utf8.txt').write_bytes(b'a1\xffb')
bad['not UTF-8'] = ('pat', None, 'not UTF-8 at byte 2')

builtin = registered = None
for host in HOSTS:
    a, err_a = render(host, '', fixture)
    b, err_b = render(host, sources, fixture)
    check(f'{host}: renders with and without registered dictionaries', a is not None and b is not None,
          err_a + err_b)
    if a is None or b is None:
        continue
    check(f'{host}: Swedish, Hungarian and Turkish registered from their sources print the built-in PDF',
          a == b)
    if builtin is None:
        builtin, registered = a, b
    check(f'{host}: the same PDF as the go host', a == builtin and b == registered)
    plain, _ = render(host, '', other)
    over, err = render(host, f'en=pat:{vowels}', other)
    check(f'{host}: a different dictionary registered for `en` overrides the built-in one',
          over is not None and over != plain, err)
    pl, err = render(host, f'pl=pat:{polish}', other)
    check(f'{host}: Polish, with no built-in dictionary, hyphenates once registered',
          pl is not None and pl != plain and pl != over, err)
    sv, _ = render(host, f'sv=pat:{vowels}', fixture)
    check(f'{host}: a different dictionary registered for `sv` overrides the built-in one',
          sv is not None and sv != a)
    for name, (fmt, _, needle) in bad.items():
        path = work / (name.replace(' ', '-') + '.txt') if name != 'not UTF-8' else work / 'not-utf8.txt'
        pdf, err = render(host, f'xx={fmt}:{path}', fixture)
        check(f'{host}: refuses {name}', pdf is None and needle in err and 'xx' in err, err[-300:])
    pdf, err = render(host, f'en_US=pat:{vowels}', fixture)
    check(f'{host}: refuses a malformed tag', pdf is None and 'BCP 47' in err, err[-300:])

if builtin is not None:
    (work / 'registered.pdf').write_bytes(registered)
    q = subprocess.run(['qpdf', '--check', str(work / 'registered.pdf')], stdout=subprocess.PIPE,
                       stderr=subprocess.PIPE)
    check('qpdf --check', q.returncode == 0, q.stdout.decode()[-300:])
if failed:
    print(f'  FAIL {len(failed)} registered-dictionary checks')
    sys.exit(1)
print(f'  ok   registered dictionaries: identical PDFs in {len(HOSTS)} hosts, overrides, a new language, refusals')
