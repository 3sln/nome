#!/usr/bin/env python3
"""The Dart package host/dart/nome (D1486), after emon's tools/dart.clj.

    bb dart                         the gate: --check, then the tests against a fresh `bb package --host c`
                                    (skips with a reason when no Dart SDK is on PATH, except under CI or NOME_REQUIRE_DART=1)
    bb dart --check                 the bindings agree with host/c/nome.h; README, CHANGELOG, LICENSE; pub get; analyze --fatal-infos
    bb dart --test [--native DIR]   dart test, with the C bundles of DIR (default dist/c)
    bb dart --stamp DIR [--publishable] [--sums SHA256SUMS]
                                    copy the package to DIR/nome with 0.0.0-dev replaced by version.edn's version and the
                                    repository-only hooks block dropped; --publishable removes `publish_to: none`; --sums writes the
                                    hook's SHA-256 table of the C bundles into the COPY (never the checkout)
    bb dart --sha-table SHA256SUMS  print the generated native_assets.g.dart for a SHA256SUMS (what --sums writes)
    bb dart --self-test             the pure parts (table, stamping, bindings check) on fixtures
"""
from pathlib import Path
import argparse, hashlib, os, re, shutil, subprocess, sys, tempfile

ROOT = Path(__file__).resolve().parents[1]
PKG = ROOT / 'host/dart/nome'
PLACEHOLDER = '0.0.0-dev'
TARGETS = ['x86_64-unknown-linux-gnu', 'aarch64-unknown-linux-gnu', 'x86_64-pc-windows-gnu', 'aarch64-apple-darwin', 'x86_64-apple-darwin']
SKIP_DIRS = {'.dart_tool', 'build'}
SKIP_FILES = {'pubspec.lock'}
HOOKS_TAIL = re.compile(r'\n# Development in this repository:.*\Z', re.S)


def version():
    return re.fullmatch(r'\{:version "([^"\n]+)"\}\s*', (ROOT / 'version.edn').read_text())[1]


def sha_table(sums_text, v):
    rows = []
    for line in sums_text.splitlines():
        m = re.fullmatch(r'([0-9a-f]{64})  (nome-c-' + re.escape(v) + r'-(.+)\.tar\.gz)', line.strip())
        if m: rows.append((m[3], m[2], m[1]))
    if not rows: raise SystemExit(f'no nome-c-{v}-*.tar.gz line in SHA256SUMS')
    body = ''.join(f"    '{t}': NativeArchive('{f}', '{h}'),\n" for t, f, h in sorted(rows))
    return ('// GENERATED at release time by `bb dart --sha-table` from the release\'s SHA256SUMS (D1486). The committed table is empty. Do not edit.\n'
            "import 'native_assets.dart';\n\nconst NativeAssetTable kNativeAssets = NativeAssetTable(\n"
            f"  version: '{v}',\n  archives: {{\n{body}  }},\n);\n")


def stamp_text(name, text, v, publishable):
    text = text.replace(PLACEHOLDER, v)
    if name == 'pubspec.yaml':
        text = HOOKS_TAIL.sub('\n', text)
        if publishable: text = re.sub(r'(?m)^publish_to: none\n', '', text)
    return text


def stamp(dest, publishable=False, sums=None):
    v = version()
    out = Path(dest) / 'nome'
    if out.exists(): shutil.rmtree(out)
    for p in sorted(PKG.rglob('*')):
        rel = p.relative_to(PKG)
        if any(part in SKIP_DIRS for part in rel.parts) or p.name in SKIP_FILES or not p.is_file(): continue
        dst = out / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        if p.suffix in ('.yaml', '.dart', '.md'): dst.write_text(stamp_text(p.name, p.read_text(), v, publishable))
        else: shutil.copyfile(p, dst)
    if sums: (out / 'lib/src/native_assets.g.dart').write_text(sha_table(Path(sums).read_text(), v))
    return out


# ---------------------------------------------------------------------------------------------------- the bindings check
def ctype(x, named):
    """`const nome_config *cfg` -> `const nome_config *` (a parameter's name dropped; spacing normalised)."""
    x = re.sub(r'\s*\*\s*', ' *', re.sub(r'\s+', ' ', x.strip())).strip()
    if named and re.search(r'[\w*]\s*\*?\s*\b\w+$', x) and len(re.findall(r'\w+', x.replace('const', ''))) > 1:
        x = re.sub(r'\s*\b\w+$', '', x)
    return x.replace(' *', ' *').strip()


def header_functions(h):
    """name -> (return type, [param types]) of nome.h's functions, normalised."""
    h = re.sub(r'/\*.*?\*/', ' ', h, flags=re.S)
    out = {}
    for ret, name, params in re.findall(r'([A-Za-z_][\w\s\*]*?)\b(nome_\w+)\s*\(([^)]*)\)\s*;', h):
        ps = [] if params.strip() in ('', 'void') else [ctype(x, True) for x in params.split(',')]
        out[name] = (ctype(ret, False), ps)
    return out


C_TO_FFI = {'void': 'ffi.Void', 'int32_t': 'ffi.Int32', 'int64_t': 'ffi.Int64', 'nome_str': 'nome_str', 'nome_medium': 'nome_medium',
            'const char *': 'ffi.Pointer<ffi.Uint8>', 'const uint8_t *': 'ffi.Pointer<ffi.Uint8>',
            'int32_t *': 'ffi.Pointer<ffi.Int32>', 'nome_config *': 'ffi.Pointer<nome_config>', 'const nome_config *': 'ffi.Pointer<nome_config>',
            'nome_engine *': 'ffi.Pointer<nome_engine>', 'const nome_engine *': 'ffi.Pointer<nome_engine>',
            # D1488: the pack handler's callbacks, as the Dart typedefs of the same names
            'void *': 'ffi.Pointer<ffi.Void>', 'nome_pack_needed_fn': 'nome_pack_needed_fn',
            'nome_pack_status_fn': 'nome_pack_status_fn', 'nome_pack_event_fn': 'nome_pack_event_fn',
            # D1623: nome_render_to's write callback
            'nome_write_fn': 'nome_write_fn',
            # seam v3: the raster backend's table of callbacks (its structs and callback typedefs are in bindings.dart)
            'const nome_raster_backend *': 'ffi.Pointer<nome_raster_backend>',
            # D1706: expanders and generators
            'nome_context *': 'ffi.Pointer<nome_context>', 'nome_expander_fn': 'nome_expander_fn',
            'nome_gen_open_fn': 'nome_gen_open_fn', 'nome_gen_next_fn': 'nome_gen_next_fn', 'nome_gen_close_fn': 'nome_gen_close_fn',
            # VT5: scenes, their diagnostics, the picture callback and the encoder table (its structs and callbacks in bindings.dart)
            'nome_scene *': 'ffi.Pointer<nome_scene>', 'const nome_scene *': 'ffi.Pointer<nome_scene>',
            'nome_diagnostic *': 'ffi.Pointer<nome_diagnostic>', 'nome_picture_fn': 'nome_picture_fn',
            'nome_encoder *': 'ffi.Pointer<nome_encoder>', 'const nome_encoder *': 'ffi.Pointer<nome_encoder>',
            # VT6: the MediaDecoder table (its structs and callbacks in bindings.dart)
            'const nome_media_decoder *': 'ffi.Pointer<nome_media_decoder>',
            # VT7: nome_scene_audio's blobs out-parameter (an array of nome_str) and nome_audio_blobs_free's array
            'nome_str * *': 'ffi.Pointer<ffi.Pointer<nome_str>>', 'nome_str *': 'ffi.Pointer<nome_str>'}


def binding_problems(h, dart):
    hf = header_functions(h)
    problems = []
    decls = re.findall(r'@ffi\.Native<(.+?) Function\((.*?)\)>\(\)\s*external [^\n]*?\b(nome_\w+)\(', dart, re.S)
    if not decls: problems.append('no @Native declaration found')
    for ret, params, name in decls:
        if name not in hf: problems.append(f'{name} is bound and not declared in nome.h'); continue
        cret, cps = hf[name]
        want_ret = C_TO_FFI.get(cret)
        want = [C_TO_FFI.get(p) for p in cps]
        got = [x.strip() for x in params.split(',')] if params.strip() else []
        if want_ret != ret.strip() or want != got:
            problems.append(f'{name}: Dart binds {ret.strip()}({", ".join(got)}), nome.h declares {cret}({", ".join(cps)})')
    for struct, fields in [('nome_medium', ['inline_size', 'first_room', 'next_room', 'mode', 'dir']), ('nome_str', ['ptr', 'len'])]:
        m = re.search(r'typedef struct \{([^{}]*?)\}\s*' + struct + ';', re.sub(r'/\*.*?\*/', ' ', h, flags=re.S), re.S)
        hfields = re.findall(r'(\w+)\s*[,;]', m[1]) if m else []
        dm = re.search(r'final class ' + struct + r' extends ffi\.Struct \{(.*?)\n\}', dart, re.S)
        dfields = re.findall(r'external [^;]*?\b(\w+);', dm[1]) if dm else []
        if hfields != fields or dfields != fields: problems.append(f'{struct}: nome.h fields {hfields}, Dart fields {dfields}')
    return problems


# ---------------------------------------------------------------------------------------------------- running dart
def dart_sdk():
    d = shutil.which('dart')
    if not d: return None
    out = subprocess.run([d, '--version'], capture_output=True, text=True)
    m = re.search(r'(\d+)\.(\d+)\.(\d+)', out.stdout + out.stderr)
    return d if m and (int(m[1]), int(m[2])) >= (3, 10) else None


def run(*args, cwd=PKG, env=None):
    print('+ ' + ' '.join(map(str, args)), flush=True)
    subprocess.run([str(a) for a in args], cwd=cwd, check=True, env=dict(os.environ, **(env or {})))


def check():
    problems = binding_problems((ROOT / 'host/c/nome.h').read_text(), (PKG / 'lib/src/bindings.dart').read_text())
    for name in ['README.md', 'CHANGELOG.md', 'LICENSE', 'pubspec.yaml']:
        if not (PKG / name).is_file(): problems.append('missing ' + name)
    if (PKG / 'LICENSE').is_file() and (PKG / 'LICENSE').read_text() != (ROOT / 'LICENSE').read_text(): problems.append('LICENSE differs from the repository\'s')
    for p in problems: print('  FAIL', p)
    if problems: sys.exit(1)
    print('  ok   the Dart bindings agree with host/c/nome.h; README, CHANGELOG, LICENSE present')
    run('dart', 'pub', 'get')
    run('dart', 'analyze', '--fatal-infos')
    print('  ok   dart analyze --fatal-infos')


def test(native):
    # The package's own pubspec names ../../../dist/c (its user-define wins over NOME_NATIVE_DIR, as in emon).
    if Path(native).resolve() != (ROOT / 'dist/c').resolve():
        raise SystemExit('the tests read the package\'s own native_dir, dist/c; got ' + str(native))
    run('dart', 'test', '--reporter', 'expanded')
    fixture = ROOT / 'examples/financial'
    # Run inside the package so Dart resolves nome and its native-assets hook.
    with tempfile.TemporaryDirectory(prefix='nome-financial-', dir=PKG / '.dart_tool') as tmp:
        script = Path(tmp) / 'ledger.dart'
        output = Path(tmp) / 'out.pdf'
        shutil.copyfile(fixture / 'ledger.dart', script)
        run('dart', 'run', script.relative_to(PKG), fixture, output)
        if hashlib.sha256(output.read_bytes()).hexdigest() != (fixture / 'output.sha256').read_text().strip():
            raise SystemExit('FAIL financial row cursor PDF digest (dart)')
        print('  ok   financial row cursor PDF digest (dart)')


def gate():
    if not dart_sdk():
        if os.environ.get('CI') or os.environ.get('NOME_REQUIRE_DART') == '1':
            print('  FAIL no Dart 3.10+ SDK on PATH (CI and NOME_REQUIRE_DART=1 insist)'); sys.exit(1)
        print('  SKIP dart: no Dart 3.10+ SDK on PATH (install it, or run the gate on CI)'); return
    check()
    run(sys.executable, ROOT / 'tools/package.py', '--host', 'c', cwd=ROOT)
    test(ROOT / 'dist/c')
    with tempfile.TemporaryDirectory(prefix='nome-dart-stamp-') as tmp:
        out = stamp(tmp, publishable=True)
        problems = [str(p.relative_to(out)) for p in out.rglob('*') if p.is_file() and PLACEHOLDER in p.read_text(errors='ignore')]
        spec = (out / 'pubspec.yaml').read_text()
        if problems or 'publish_to' in spec or 'native_dir' in spec or f'version: {version()}' not in spec:
            print('  FAIL the stamped package:', problems or spec); sys.exit(1)
        print('  ok   the stamped, publishable package carries', version(), 'and no repository-only hooks block')
    print('  ok   dart: PASS')


def self_test():
    fails = []
    def t(label, ok):
        print(('  ok   ' if ok else '  FAIL ') + label)
        if not ok: fails.append(label)
    sums = ''.join(f'{"ab" * 32}  nome-c-1.2.3-{x}.tar.gz\n' for x in TARGETS) + f'{"cd" * 32}  nome-pod-1.2.3-x86_64-unknown-linux-gnu.tar.gz\n'
    table = sha_table(sums, '1.2.3')
    t('sha-table: one row per C bundle, none for the pod', table.count('NativeArchive(') == 5 and 'pod' not in table and "version: '1.2.3'" in table)
    try: sha_table(sums, '9.9.9'); t('sha-table: no line for the version refused', False)
    except SystemExit: t('sha-table: no line for the version refused', True)
    spec = (PKG / 'pubspec.yaml').read_text()
    st = stamp_text('pubspec.yaml', spec, '1.2.3', True)
    t('stamp: version, no publish_to, no hooks block', 'version: 1.2.3' in st and 'publish_to' not in st and 'native_dir' not in st and PLACEHOLDER not in st)
    t('stamp: not publishable keeps publish_to', 'publish_to: none' in stamp_text('pubspec.yaml', spec, '1.2.3', False))
    h = (ROOT / 'host/c/nome.h').read_text(); dart = (PKG / 'lib/src/bindings.dart').read_text()
    t('bindings agree with nome.h', binding_problems(h, dart) == [])
    t('a changed parameter type is named', any('nome_config_limit' in p for p in binding_problems(h, dart.replace('ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Int32)>()\nexternal int nome_config_limit', 'ffi.Pointer<ffi.Uint8>, ffi.Int32, ffi.Int64)>()\nexternal int nome_config_limit'))))
    t('a function nome.h lacks is named', any('nome_nothing' in p for p in binding_problems(h, dart.replace('external void nome_bytes_free(', 'external void nome_nothing('))))
    t('a reordered medium field is named', any('nome_medium' in p for p in binding_problems(h, dart.replace('external int first_room;', 'external int first_roomx;'))))
    if fails: print('self-test FAILED:', ', '.join(fails)); sys.exit(1)
    print('self-test ok')


def main():
    a = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    a.add_argument('--check', action='store_true'); a.add_argument('--test', action='store_true'); a.add_argument('--native', default=str(ROOT / 'dist/c'))
    a.add_argument('--stamp'); a.add_argument('--publishable', action='store_true'); a.add_argument('--sums')
    a.add_argument('--sha-table'); a.add_argument('--self-test', action='store_true')
    o = a.parse_args()
    if o.self_test: self_test()
    elif o.sha_table: sys.stdout.write(sha_table(Path(o.sha_table).read_text(), version()))
    elif o.stamp: print(stamp(o.stamp, o.publishable, o.sums))
    elif o.check: check()
    elif o.test: test(o.native)
    else: gate()


if __name__ == '__main__':
    main()
