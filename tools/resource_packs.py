#!/usr/bin/env python3
"""Write nome's resource packs (B15) from release/packs.json.

    python3 tools/resource_packs.py build [NAME...] --out DIR [--offline]
    python3 tools/resource_packs.py list

A pack is one file, `nome-pack-NAME.nomepack`, in the format kin/respack.kin
documents and reads: the pack's hyphenation dictionaries and segmentation
word lists (each the upstream file exactly as `release/resources.tsv` pins
it, registered for the tag packs.json gives), its pack fonts (the pinned faces of
release/font-packs.json) and the licence notices for both. The bytes are a
function of the pinned members alone, so a pack's SHA-256 is pinned in the
catalogue beside them. A pack with a word list is version 2 (kind 4
entries); every other pack stays version 1, byte for byte what it was.

Members come from the vendored copies under test/ when their digests match,
else from `.cache/resource-packs/<sha256>`, else (unless --offline) from
their pinned HTTPS URLs, verified by size and SHA-256 before use. Nothing
else is read.
"""
from pathlib import Path
import argparse, hashlib, json, subprocess, sys

ROOT = Path(__file__).resolve().parents[1]
CACHE = ROOT / '.cache/resource-packs'
VENDORED = [ROOT / 'test/hyphen', ROOT / 'test/fonts', ROOT / 'test/segment']
KINDS = {'hyphenation': 1, 'font': 2, 'notice': 3, 'segmentation': 4}


def catalogue():
    rows = {}
    for line in (ROOT / 'release/resources.tsv').read_text().splitlines():
        if not line or line.startswith('#'):
            continue
        c = line.split('\t')
        rows[c[1]] = dict(kind=c[0], id=c[1], tags=c[2].split(','), format=c[3], bytes=int(c[4]), sha256=c[5],
                          licence=c[6], use=c[7], version=c[8], url=c[9])
    return rows


def definitions():
    return json.loads((ROOT / 'release/packs.json').read_text())


def vendored():
    found = {}
    for root in VENDORED:
        for p in sorted(root.rglob('*')):
            if p.is_file() and p.stat().st_size > 0:
                found.setdefault(hashlib.sha256(p.read_bytes()).hexdigest(), p)
    return found


_VENDORED = None


def fetch(url, size, sha256, offline):
    """The pinned bytes: vendored, cached, or downloaded and verified."""
    global _VENDORED
    if _VENDORED is None:
        _VENDORED = vendored()
    if sha256 in _VENDORED:
        return _VENDORED[sha256].read_bytes()
    cached = CACHE / sha256
    if cached.is_file():
        data = cached.read_bytes()
        if len(data) == size and hashlib.sha256(data).hexdigest() == sha256:
            return data
        cached.unlink()
    if offline:
        raise LookupError(f'{url} is neither vendored nor cached and --offline was given')
    assert url.startswith('https://raw.githubusercontent.com/'), url
    CACHE.mkdir(parents=True, exist_ok=True)
    part = CACHE / (sha256 + '.part')
    subprocess.run(['curl', '--disable', '-sSf', '--proto', '=https', '--max-redirs', '0',
                    '--max-filesize', str(size), '-o', str(part), url], check=True)
    data = part.read_bytes()
    if len(data) != size or hashlib.sha256(data).hexdigest() != sha256:
        part.unlink()
        raise ValueError(f'{url}: not the pinned bytes')
    part.rename(cached)
    return data


def members(name, rows=None, defs=None):
    """[(kind, key, format, catalogue row or licence pin)], in pack order."""
    rows = rows or catalogue()
    defs = defs or definitions()
    spec = defs['packs'][name]
    out = []
    for tag, rid in spec.get('dictionaries', []):
        r = rows[rid]
        assert r['kind'] == 'hyphenation' and r['use'] == 'ship', (name, rid)
        out.append(('hyphenation', tag, r['format'], r))
    for tag, rid in spec.get('segmentation', []):
        r = rows[rid]
        assert r['kind'] == 'segmentation' and r['use'] == 'ship', (name, rid)
        out.append(('segmentation', tag, r['format'], r))
    for font in spec.get('fonts', []):
        r = rows['font/' + font]
        assert r['use'] == 'ship', (name, font)
        out.append(('font', font, '', r))
    return out


def notices(name, ms, offline):
    """The pack's notices: one file a licence, in first-use order."""
    defs = definitions()
    fonts = json.loads((ROOT / 'release/font-packs.json').read_text())
    seen, out = set(), []
    for kind, key, _, r in ms:
        if kind in ('hyphenation', 'segmentation'):
            local = defs['notices'].get(r['id'])
            if local:
                if local in seen:
                    continue
                seen.add(local)
                out.append((Path(local).name, (ROOT / local).read_bytes()))
            else:
                text = (f"{r['id']}: hyphenation patterns for `{key}`, the unmodified upstream file\n"
                        f"{r['url']}\n(version {r['version']}, {r['bytes']} bytes, SHA-256 {r['sha256']}).\n"
                        f"Licence: {r['licence']}. The file carries its own copyright and licence terms in its header,\n"
                        f"which apply to it as distributed in this pack.\n")
                out.append((r['id'].replace('/', '-') + '.txt', text.encode()))
        else:
            lic = fonts['packs'][key]['license']
            if lic in seen:
                continue
            seen.add(lic)
            pin = fonts['licenses'][lic]
            out.append((f'{lic}-LICENSE.txt', fetch(pin['url'], pin['bytes'], pin['sha256'], offline)))
    return out


def write(name, offline=False, rows=None):
    """The pack's bytes (kin/respack.kin's format, version 1, or 2 with a word list)."""
    ms = members(name, rows)
    entries = [(KINDS[k], key, fmt, fetch(r['url'], r['bytes'], r['sha256'], offline)) for k, key, fmt, r in ms]
    entries += [(KINDS['notice'], key, '', data) for key, data in notices(name, ms, offline)]
    out = bytearray(b'NOMEPACK' + bytes([version(ms)]))
    out += bytes([len(name)]) + name.encode('ascii')
    out += len(entries).to_bytes(2, 'big')
    for kind, key, fmt, data in entries:
        k, f = key.encode('ascii'), fmt.encode('ascii')
        assert 0 < len(k) < 256 and len(f) < 256 and len(data) < 1 << 31
        out += bytes([kind, len(k)]) + k + bytes([len(f)]) + f + len(data).to_bytes(4, 'big') + data
    return bytes(out)


def version(ms):
    return 2 if any(k == 'segmentation' for k, _, _, _ in ms) else 1


def row(name, data, rows=None):
    """The pack's catalogue row (release/resources.tsv)."""
    ms = members(name, rows)
    tags = []
    for k, key, _, _ in ms:
        if k in ('hyphenation', 'segmentation') and key not in tags:
            tags.append(key)
    licences = []
    for _, _, _, r in ms:
        if r['licence'] not in licences:
            licences.append(r['licence'])
    spec = '+'.join((f'{key}={r["id"]}' if k in ('hyphenation', 'segmentation') else r['id']) for k, key, _, r in ms)
    return dict(kind='pack', id='pack/' + name, tags=tags or [name], format='nomepack', bytes=len(data),
                sha256=hashlib.sha256(data).hexdigest(), licence=' AND '.join(f'({x})' if ' ' in x else x for x in licences),
                use='ship', version=f'nome pack v{version(ms)}', url='pack:' + spec)


def main():
    a = argparse.ArgumentParser(description=__doc__.split('\n')[0])
    a.add_argument('command', choices=['build', 'list'])
    a.add_argument('names', nargs='*')
    a.add_argument('--out', type=Path)
    a.add_argument('--offline', action='store_true')
    o = a.parse_args()
    names = o.names or list(definitions()['packs'])
    if o.command == 'list':
        for n in names:
            print(n, ' '.join((k + ':' + key) for k, key, _, _ in members(n)))
        return
    o.out.mkdir(parents=True, exist_ok=True)
    for n in names:
        data = write(n, o.offline)
        dst = o.out / f'nome-pack-{n}.nomepack'
        dst.write_bytes(data)
        print(f'  {dst.name} {len(data)} bytes sha256 {hashlib.sha256(data).hexdigest()}')


if __name__ == '__main__':
    main()
