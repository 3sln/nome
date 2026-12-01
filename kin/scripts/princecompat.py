#!/usr/bin/env python3
"""Generate kin/pctable.kin and docs/prince-compat.md from B26's mapping table.

    python3 kin/scripts/princecompat.py [--stdout]          the kin table
    python3 kin/scripts/princecompat.py --docs [--stdout]   the docs page

THE DATA IS docs/research/data/prince-compat.edn (D1417): one record per name
in Prince's published CSS surface, classified exact, differs, refused or
unsupported. `nome.prince` (kin/prince.kin) reads what this writes; nothing in
four languages spells a Prince name by hand (D1418, B26 leaves 2-3).

WHAT IS DERIVED HERE AND NOT IN THE DATA is how each name is FOUND in a sheet:
a declaration name, an at-keyword, a function, a keyword inside a value, a unit,
a page or element pseudo-class, or a media type. Most records say so by their
`:kind` and spelling (`@leftnote`, `prince-color(...)`, `:recto`, `pvw`); the
few whose `:prince-name` is a description rather than a token are spelled out
in OVERRIDES below, and the ones no token identifies (a JavaScript feature, a
link fragment, `counter()`'s policy argument) are listed in NOT_IN_A_SHEET and
get no match row -- the docs page says so for each.
"""
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[2]
DATA = ROOT / 'docs/research/data/prince-compat.edn'

CLASSES = ['exact', 'differs', 'refused', 'unsupported']

# Match kinds, `nome.prince`'s `pm-*` constants.
DECL, PDF_DECL, AT, FUNCTION, VALUE, UNIT, PSEUDO, PSEUDO_FN, MEDIA, VALUE_RENAME = range(10)
KIND_WORDS = {DECL: 'declaration', PDF_DECL: '@prince-pdf descriptor', AT: 'at-keyword',
              FUNCTION: 'function', VALUE: 'keyword', UNIT: 'unit', PSEUDO: 'pseudo-class',
              PSEUDO_FN: 'pseudo-class function', MEDIA: 'media type'}

# Records whose name is a description: (kind, token, the property it must be in or '').
OVERRIDES = {
    'clear (inside | outside | page | column | end)':
        [(VALUE, w, 'clear') for w in ('inside', 'outside', 'page', 'column', 'end')],
    'prince-no-kerning (font-variant)': [(VALUE, 'prince-no-kerning', '')],
    'prince-no-fallback (font-family)': [(VALUE, 'prince-no-fallback', '')],
    'prince-expand-all (hyphens)': [(VALUE, 'prince-expand-all', '')],
    '-prince-prefer (break-*/orphans/widows)': [(VALUE, '-prince-prefer', '')],
    '-prince-full (widows)': [(VALUE, '-prince-full', '')],
    'prince-column-footnote (float, Prince 13 spelling)': [(VALUE, 'prince-column-footnote', 'float')],
    'prince-column-inline-footnote (float, Prince 13)': [(VALUE, 'prince-column-inline-footnote', '')],
    'prince-snap (float, Prince 13)': [(VALUE, 'prince-snap', '')],
    'fixed bleed (background-attachment)': [(VALUE, 'bleed', 'background-attachment')],
    'text-align inside | outside': [(VALUE, 'inside', 'text-align'), (VALUE, 'outside', 'text-align')],
    'key(string) / command(ident) / zoom()': [(FUNCTION, 'key', ''), (FUNCTION, 'command', ''), (FUNCTION, 'zoom', '')],
    'recompress-jpeg() / convert-to-jpeg()': [(FUNCTION, 'recompress-jpeg', ''), (FUNCTION, 'convert-to-jpeg', '')],
    # css-shapes' rect() is a basic shape nome reads; Prince lists the clip one.
    'rect()': [(FUNCTION, 'rect', 'clip')],
    'prince (custom --media type)': [(MEDIA, 'prince', '')],
    ':nth-of-group(N)': [(PSEUDO_FN, 'nth-of-group', '')],
    ':contains(text)': [(PSEUDO_FN, 'contains', '')],
}
# No token in a stylesheet identifies these; they are documented, never diagnosed.
NOT_IN_A_SHEET = {
    'counter() / counters() with policy arg', 'attr(... idref)',
    'JavaScript in the input document', '<input type="prince-pdf-signature">',
    'pdf-action: URL scheme', 'file.pdf#nameddest= / #page= link fragments',
}
# Records `nome.prince` names, for the behaviour that is not a rename.
SPECIAL = {
    '-prince-pdf-role-map': 'role-map', 'float-reference': 'float-reference',
    '-prince-float-reference': 'prince-float-reference', 'float-placement': 'float-placement',
    '-prince-float-placement': 'prince-float-placement', '-prince-pdf-profile': 'profile',
    '-prince-pdf-tagged': 'tagged', '-prince-pdf-output-intent': 'output-intent',
    '-prince-pdf-color-conversion': 'color-conversion', '-prince-pdf-form': 'form',
}


# The fixed words `nome.prince` writes or compares: the class names of a
# diagnostic, the role-map expansion's rule, the Prince 17 column footnote's
# rewrite, and the job settings `nome migrate` prints (docs/settings.md's own
# spellings, which every binding accepts).
WORDS = [('exact', 'exact'), ('differs', 'differs'), ('refused', 'refused'),
         ('unsupported', 'unsupported'), ('sep', ': '), ('nome', ', nome '), ('nl', '\n'),
         ('role-open', ' { -nome-pdf-role: '), ('role-close', ' }'),
         ('float', 'float'), ('colnote', '-nome-column-footnote'), ('footnote', 'footnote'),
         ('column', 'column'), ('prefix', '-nome-'), ('auto', 'auto'), ('none', 'none'),
         ('false', 'false'), ('disable', 'disable'), ('enable', 'enable'),
         ('output-intent', 'output-intent'), ('url', 'url'),
         ('set-conformance', 'conformance=PDF/A-'), ('set-pdf-ua', 'pdf-ua=yes'),
         ('set-pdf-x', 'pdf-x='), ('set-output-intent', 'output-intent='),
         ('set-cmyk', 'color-conversion=cmyk'), ('set-forms', 'forms=interactive'),
         ('set-extensions', 'extensions=on'), ('pdfa', 'PDF/A-'), ('pdfua1', 'PDF/UA-1'),
         ('pdfx1a', 'PDF/X-1a'), ('pdfx3', 'PDF/X-3'), ('pdfx4', 'PDF/X-4')]


def edn(text):
    """The subset of EDN the table uses: a vector of flat maps whose values are
    strings, keywords, nil, booleans, or (`:values`) a map of strings."""
    tokens = [t for t in re.findall(r'"(?:[^"\\]|\\.)*"|;[^\n]*|[{}\[\]]|[^\s,{}\[\]";]+', text)
              if not t.startswith(';')]
    pos = 0

    def read():
        nonlocal pos
        t = tokens[pos]; pos += 1
        if t in '[{':
            out = []
            while tokens[pos] not in ']}':
                out.append(read())
            pos += 1
            return out if t == '[' else dict(zip(out[::2], out[1::2]))
        if t.startswith('"'):
            return re.sub(r'\\(.)', lambda m: {'n': '\n', 't': '\t'}.get(m[1], m[1]), t[1:-1])
        return {'nil': None, 'true': True, 'false': False}.get(t, t)
    return read()


def records():
    rows = edn(DATA.read_text())
    for r in rows:
        assert r[':class'] in {':' + c for c in CLASSES}, r
    return rows


def matches(i, r):
    """The ways record `i` is found in a sheet: (kind, token, scope, rewrite)."""
    name, kind, cls = r[':prince-name'], r[':kind'], r[':class'][1:]
    target = r.get(':nome-target') or ''
    if r.get(':standard') and cls == 'exact':
        return []                      # nome's own name: nothing to find
    if name in NOT_IN_A_SHEET:
        return []
    found = OVERRIDES.get(name)
    if found is None:
        if kind in (':property', ':descriptor') and re.fullmatch(r'-?[a-z][a-z0-9-]*', name):
            found = [(PDF_DECL if kind == ':descriptor' and name.startswith('-prince-pdf-') else DECL, name, '')]
        elif kind in (':at-rule', ':margin-box') and re.fullmatch(r'@-?[a-z][a-z0-9-]*', name):
            found = [(AT, name[1:], '')]
        elif kind == ':function' and re.fullmatch(r'-?[a-z][a-z0-9-]*\(.*\)', name):
            found = [(FUNCTION, name.split('(')[0], '')]
        elif kind in (':page-selector', ':selector') and re.fullmatch(r':[a-z][a-z0-9-]*', name):
            found = [(PSEUDO, name[1:], '')]
        elif kind == ':unit' and re.fullmatch(r'[a-z]+', name):
            found = [(UNIT, name, '')]
        else:
            raise SystemExit(f'princecompat.py: no way to find {name!r} in a sheet; '
                             'add it to OVERRIDES or NOT_IN_A_SHEET')
    out = []
    for k, token, scope in found:
        rewrite = ''
        if cls == 'exact':
            rewrite = target
            if k == PDF_DECL:
                assert target.startswith('@-nome-pdf '), (name, target)
                rewrite = target[len('@-nome-pdf '):]
            if k == AT:
                assert target.startswith('@'), (name, target)
                rewrite = target[1:]
            if rewrite == token:
                rewrite = ''               # the same name: found, never rewritten
                if not r.get(':values'):
                    continue
        out.append((k, token, scope, rewrite))
    for prince, nome in (r.get(':values') or {}).items():
        assert cls == 'exact', name
        out.append((VALUE_RENAME, prince, name, None if nome == ':omit' else nome))
    return out


class Arena:
    def __init__(self):
        self.data = bytearray(); self.seen = {}

    def add(self, s):
        if s is None:
            return (0, -1)
        b = s.encode()
        if b not in self.seen:
            at = self.data.find(b) if b else 0
            if at < 0:
                at = len(self.data); self.data.extend(b)
            self.seen[b] = at
        return (self.seen[b], len(b))


def kin(rows):
    arena = Arena()
    recs, rows_out, special = [], [], {}
    for i, r in enumerate(rows):
        if r[':prince-name'] in SPECIAL:
            special[SPECIAL[r[':prince-name']]] = i
        found = matches(i, r)
        # Only a name that can be found in a sheet is ever reported, so only
        # those carry their words (a length of -1 for the rest).
        n = arena.add(r[':prince-name'] if found else None)
        t = arena.add((r.get(':nome-target') or '') if found else None)
        note = arena.add((r.get(':note') or '') if found else None)
        recs.extend([CLASSES.index(r[':class'][1:]), 1 if r.get(':standard') else 0,
                     n[0], n[1], t[0], t[1], note[0], note[1]])
        for k, token, scope, rewrite in found:
            assert token == token.lower(), token
            a = arena.add(token); s = arena.add(scope.lower()); w = arena.add(rewrite)
            rows_out.extend([i, k, a[0], a[1], s[0], s[1], w[0], w[1]])
    assert set(special) == set(SPECIAL.values()), set(SPECIAL.values()) - set(special)
    words = []
    for _, w in WORDS:
        words.extend(arena.add(w))
    lines = [';; Generated by kin/scripts/princecompat.py from docs/research/data/prince-compat.edn',
             ';; (B26, D1417 and D1418) -- do not edit. The logic is `nome.prince`\'s.',
             ';;',
             ';; FOUR FLAT ARRAYS. `pc-bytes` holds every string back to back. A',
             ';; RECORD (stride 8) is one row of the table: class (0 exact, 1 differs,',
             ';; 2 refused, 3 unsupported), standard, then the Prince name, the nome',
             ';; target and the note as offset/length pairs (a length of -1 is none).',
             ';; A MATCH (stride 8) is one way a record is found in a sheet: record,',
             ';; kind (`pm-*`), the token, the property it must be in (length 0: any),',
             ';; and the rewrite (length 0: none, -1: drop the declaration). A WORD is',
             ';; an offset and length, `pc-w-*` naming them.',
             '(ns nome.pctable',
             '  (:require [nome.lang :refer [I32]]',
             '            [kin.lang :refer [defdata defn return]]))', '']
    lines.append(f'(defn ^:pub ^I32 pc-records [] (return {len(rows)}))')
    lines.append(f'(defn ^:pub ^I32 pc-matches [] (return {len(rows_out) // 8}))')
    for name in sorted(special):
        lines.append(f'(defn ^:pub ^I32 pc-rec-{name} [] (return {special[name]}))')
    for i, (name, _) in enumerate(WORDS):
        lines.append(f'(defn ^:pub ^I32 pc-w-{name} [] (return {i}))')
    lines.append('')

    def data(name, vals, accessor):
        lines.append(f'(defdata ^:pub {name}\n  :emitter kin.lang/flat-array\n  :data [')
        lines.extend('    ' + ' '.join(map(str, vals[i:i + 20])) for i in range(0, len(vals), 20))
        lines.append('  ]\n  :accessors {' + accessor + '})\n')
    data('pc-bytes', list(arena.data), '^I32 pc-byte [^I32 ignored ^I32 i]')
    data('pc-recs', recs, '^I32 pc-rec-cell [^I32 ignored ^I32 i]')
    data('pc-rows', rows_out, '^I32 pc-match-cell [^I32 ignored ^I32 i]')
    data('pc-words', words, '^I32 pc-word-cell [^I32 ignored ^I32 i]')
    return '\n'.join(lines).rstrip('\n') + '\n'


def cell(s):
    return (s or '').replace('|', '\\|').replace('\n', ' ')


def docs(rows):
    counts = {c: sum(1 for r in rows if r[':class'] == ':' + c) for c in CLASSES}
    found = sum(1 for i, r in enumerate(rows) if matches(i, r))
    lines = ['<!-- Generated by kin/scripts/princecompat.py from docs/research/data/prince-compat.edn. -->',
             '# Prince compatibility', '',
             'nome reads stylesheets written for Prince through an opt-in bridge, the',
             '`prince-compat` [setting](settings.md#prince-compatibility), and rewrites them',
             'once with `nome migrate --from prince`. Both are driven by the table below,',
             'which is B26\'s classification of every name in Prince\'s published CSS',
             'surface (D1417; method and caveats in',
             '[the research note](research/prince-compat.md)). [SPEC 12.4](../SPEC.md#124-the-prince-compatibility-bridge)',
             'is the policy.', '',
             f'{len(rows)} names: {counts["exact"]} exact, {counts["differs"]} differ, '
             f'{counts["refused"]} refused, {counts["unsupported"]} unsupported.', '',
             '- **exact**: rewritten to the nome or standard name in the last column (a',
             '  standard name Prince also documents is already nome\'s and is left alone).',
             '- **differs**: nome has a related feature that behaves differently; the',
             '  note says how. Left as written, with a diagnostic.',
             '- **refused**: SPEC 12.3. Left as written, with a diagnostic.',
             '- **unsupported**: nothing in nome. Left as written, with a diagnostic.', '',
             'With `prince-compat` on, each name that is not exact is reported once per',
             'document through the projection\'s warnings (`nome: warning: prince-compat:` on',
             'the CLI). "Found as" is how the name is recognised in a sheet; a name with',
             'nothing there is not a stylesheet token and is never reported. A standard',
             'exact name needs no finding.', '',
             '| Prince | Kind | Class | nome | Found as | Note |',
             '| --- | --- | --- | --- | --- | --- |']
    for i, r in enumerate(rows):
        how = sorted({KIND_WORDS[k] + (f' in `{s}`' if s and k == VALUE else '')
                      for k, _, s, _ in matches(i, r) if k != VALUE_RENAME})
        target = r.get(':nome-target') or ''
        values = r.get(':values') or {}
        if values:
            target += ' (' + ', '.join(f'{p} → {"omitted" if n == ":omit" else n}' for p, n in values.items()) + ')'
        lines.append(f'| `{cell(r[":prince-name"])}` | {r[":kind"][1:]} | {r[":class"][1:]} | '
                     f'{"`" + cell(target) + "`" if target else ""} | {", ".join(how)} | {cell(r.get(":note"))} |')
    assert found > 0
    return '\n'.join(lines) + '\n'


def main():
    rows = records()
    if '--docs' in sys.argv:
        text, path = docs(rows), ROOT / 'docs/prince-compat.md'
    else:
        text, path = kin(rows), ROOT / 'kin/pctable.kin'
    if '--stdout' in sys.argv:
        sys.stdout.write(text)
    elif '--check' in sys.argv:
        if path.read_text() != text:
            raise SystemExit(f'{path.relative_to(ROOT)} is stale; run kin/scripts/princecompat.py')
    else:
        path.write_text(text)


if __name__ == '__main__':
    main()
