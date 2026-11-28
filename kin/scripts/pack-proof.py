#!/usr/bin/env python3
"""B15: resource packs and slim builds in all four native hosts.

    python3 kin/scripts/pack-proof.py DRIVERS SLIM_DRIVERS PACKS

DRIVERS and SLIM_DRIVERS hold `kin/scripts/driver build`'s binaries, the
second built with NOME_SLIM=1 (no bundled dictionaries); PACKS holds
tools/resource_packs.py's packs. test/hyphen/bundled.html (the ten bundled
languages and English) must render the same PDF:

  - in a default build, in every host;
  - in a slim build with `hyphenation-bundled` registered (NOME_PACKS), with
    the ten one-language packs, and with the regional packs that hold them;
  - in a default build with the bundled pack registered again on top;

and a slim build without packs must render another PDF (nothing but English
hyphenates), the same in every host. Fonts: test/fonts/packs.html renders
the same with its Devanagari and Bengali faces registered as font packs
(NOME_FONT_PACKS) and inside a resource pack, and so with `south-asia`.
Malformed packs are refused at registration, the config unchanged, in every
host.
"""
from pathlib import Path
import os
import subprocess
import sys
import tempfile

repo = Path(__file__).resolve().parents[2]
drivers, slim, packs = Path(sys.argv[1]), Path(sys.argv[2]), Path(sys.argv[3])
HOSTS = ['go', 'rust', 'java', 'csharp']
ONE = ['da', 'de', 'es', 'fr', 'hu', 'it', 'nl', 'pt', 'sv', 'tr']
REGIONS = ['europe-west', 'europe-nordic', 'europe-central-east']
failed = []


def binary(where, host):
    return where / ('render-java' if host == 'java' else 'driver-' + host)


def render(where, host, fixture, env, base='https://hyphen.test/'):
    out = subprocess.run([str(binary(where, host)), '--stage=render', '--base=' + base,
                          '--root=' + str(repo / 'test'), str(fixture)],
                         stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=900,
                         env=dict(os.environ, **env))
    if out.returncode != 0:
        return None, out.stderr.decode(errors='replace')
    numbers = list(map(int, out.stdout.split()))
    pdf = bytes(numbers[1:])
    assert numbers[0] == len(pdf), 'PDF framing'
    return pdf, ''


def check(name, ok, detail=''):
    print(('  ok   ' if ok else '  FAIL ') + name + ('' if ok or not detail else ': ' + detail[:300]))
    if not ok:
        failed.append(name)


def pack(name, entries, version=1):
    """kin/respack.kin's format, written again here, independently."""
    out = bytearray(b'NOMEPACK' + bytes([version])) + bytes([len(name)]) + name.encode() + len(entries).to_bytes(2, 'big')
    for kind, key, fmt, data in entries:
        out += bytes([kind, len(key)]) + key.encode() + bytes([len(fmt)]) + fmt.encode()
        out += len(data).to_bytes(4, 'big') + data
    return bytes(out)


work = Path(tempfile.mkdtemp(prefix='nome-pack-proof.'))
fixture = repo / 'test/hyphen/bundled.html'
path = lambda n: str(packs / f'nome-pack-{n}.nomepack')
have = lambda n: (packs / f'nome-pack-{n}.nomepack').is_file()
cases = [('a slim build with the bundled pack', slim, [path('hyphenation-bundled')]),
         ('a slim build with the ten one-language packs', slim, [path('hyphenation-' + n) for n in ONE]),
         ('a default build with the bundled pack again', drivers, [path('hyphenation-bundled')])]
if all(have(r) for r in REGIONS):
    cases.append(('a slim build with the three European packs', slim, [path(r) for r in REGIONS]))
else:
    print('  SKIP the regional packs are not built (tools/resource_packs.py build fetches them)')

font_dir = repo / 'test/fonts'
faces = {'devanagari': font_dir / 'NotoSansDevanagari-Regular.ttf', 'bengali': font_dir / 'NotoSansBengali-Regular.ttf'}
fontpack = work / 'fonts.nomepack'
fontpack.write_bytes(pack('fonts-test', [(2, n, '', p.read_bytes()) for n, p in faces.items()]
                          + [(3, 'OFL.txt', '', (font_dir / 'NotoSansIndic-OFL.txt').read_bytes())]))
font_spec = ';'.join(f'{n}={p}' for n, p in faces.items())
face = bytearray(faces['bengali'].read_bytes())
face[len(face) // 2] ^= 1
flipped = bytes(face)
bad = {
    'a truncated pack': fontpack.read_bytes()[:-1],
    'a face that is not the pinned one': pack('bad', [(2, 'bengali', '', flipped)]),
    'a dictionary nome refuses': pack('bad', [(1, 'pl', 'pat', b'a1 e1'), (1, 'cs', 'pat', b'a12b')]),
    'another version': b'NOMEPACK\x04' + pack('bad', [(3, 'n', '', b'x')])[9:],
}


def entries_of(data):
    """A pack's entries as (kind, key, format, bytes), read here independently."""
    at = 10 + data[9]
    count, at, out = int.from_bytes(data[at:at + 2], 'big'), at + 2, []
    for _ in range(count):
        kind, klen = data[at], data[at + 1]
        key = data[at + 2:at + 2 + klen].decode()
        at += 2 + klen
        flen = data[at]
        fmt = data[at + 1:at + 1 + flen].decode()
        at += 1 + flen
        n = int.from_bytes(data[at:at + 4], 'big')
        out.append((kind, key, fmt, data[at + 4:at + 4 + n]))
        at += 4 + n
    return out


# B21: a precompiled dictionary (kind 5) whose units are not a trie nome may
# walk is refused at registration, by name, in every host.
if have('hyphenation-it'):
    trie = [e for e in entries_of(Path(path('hyphenation-it')).read_bytes()) if e[0] == 5][0][3]
    outside = bytearray(trie)
    outside[8 + 1 + 3 * trie[8]:8 + 1 + 3 * trie[8] + 2] = b'\x3e\x00'
    bad['a precompiled trie that addresses a unit outside itself'] = pack('bad', [(5, 'it', '', bytes(outside))], 3)
    bad['a precompiled trie with a unit of 64'] = pack('bad', [(5, 'it', '', trie[:20] + b'\x40' + trie[21:])], 3)
    bad['a precompiled dictionary in a version 1 pack'] = pack('bad', [(5, 'it', '', trie)])

for name, data in bad.items():
    (work / (name.replace(' ', '-') + '.nomepack')).write_bytes(data)

reference = None
for host in HOSTS:
    pdf, err = render(drivers, host, fixture, {})
    check(f'{host}: the default build renders the ten bundled languages', pdf is not None, err)
    if pdf is None:
        continue
    if reference is None:
        reference = pdf
    check(f'{host}: the same PDF as the go host', pdf == reference)
    bare, err = render(slim, host, fixture, {})
    check(f'{host}: a slim build without packs renders', bare is not None, err)
    check(f'{host}: and does not hyphenate them', bare is not None and bare != pdf)
    if host == 'go':
        slim_reference = bare
    check(f'{host}: the same slim PDF as the go host', bare == slim_reference)
    for what, where, paths in cases:
        got, err = render(where, host, fixture, {'NOME_PACKS': ';'.join(paths)})
        check(f'{host}: {what} prints the default build\'s PDF', got == pdf, err)
    fonts, err = render(drivers, host, font_dir / 'packs.html', {'NOME_FONT_PACKS': font_spec}, 'https://fonts.test/')
    packed, err2 = render(slim, host, font_dir / 'packs.html', {'NOME_PACKS': str(fontpack)}, 'https://fonts.test/')
    check(f'{host}: a resource pack\'s faces draw as the same font packs do', fonts is not None and packed == fonts, err or err2)
    if have('south-asia'):
        region, err = render(slim, host, font_dir / 'packs.html', {'NOME_PACKS': path('south-asia')}, 'https://fonts.test/')
        check(f'{host}: and south-asia\'s', region == fonts, err)
    for name in bad:
        got, err = render(drivers, host, fixture, {'NOME_PACKS': str(work / (name.replace(' ', '-') + '.nomepack'))})
        check(f'{host}: refuses {name}', got is None and 'resource pack' in err, err or 'rendered')

if failed:
    print(f'  FAIL {len(failed)} pack checks')
    sys.exit(1)
print('  ok   resource packs: slim builds with packs print the default PDFs in 4 hosts; fonts; refusals')
