#!/usr/bin/env python3
"""Stage the browser playground (D1597, after emon's `bb demo`) into a static site.

    bb demo [--out DIR] [--wasm nome.wasm] [--check] [--serve [PORT]]

  --out DIR    the site (default .cache/demo/site); emptied first
  --wasm FILE  a serial module already built; without it `kin/scripts/wasm --build-only` builds one
  --check      then drive it in headless Chrome (tools/demo-check.mjs): render through the page's own Worker
               and compare with the same render in Node, and surface a refusal's kind and code. Without
               Chrome it SKIPs (FAILs under NOME_REQUIRE_TOOLS=1). `bb wasm` runs it on the module it built.
  --serve      then serve it at http://127.0.0.1:8080/ (or PORT)

The site is files, no bundler (GitHub Pages serves them as they are):

  index.html style.css app.js worker.js     demo/
  examples/*.html                           demo/examples/, and the repository's examples/invoice and examples/report
  nome.wasm                                 the serial module (the threaded one needs cross-origin isolation, which Pages cannot give)
  sdk/js/nome.mjs                           sdk/js, stamped with version.edn's version as `bb package` stamps it
  sdk/fonts/                                the @3sln/nome-fonts package's files: index.mjs, the fourteen faces, their licences and notices
  LICENSE.txt THIRD_PARTY_NOTICES.txt notices.html build.json

`bb site` puts this at /demo/ of the documentation site (pages.yml).
"""
from pathlib import Path
import argparse, hashlib, html, json, os, re, shutil, subprocess, sys, tempfile

ROOT = Path(__file__).resolve().parents[1]
MiB = 1024 * 1024
# Raw sizes (before the server's compression). The module is most of the first load; the faces load only when a document's font-family reaches them.
BUDGETS = {'first': 16 * MiB, 'site': 24 * MiB}


def version():
    return re.fullmatch(r'\{:version "([^"]+)"\}\s*', (ROOT / 'version.edn').read_text())[1]


def build_wasm(tmp):
    env = dict(os.environ, NOME_WASM_DIR=str(tmp))
    r = subprocess.run([str(ROOT / 'kin/scripts/wasm'), '--build-only'], cwd=ROOT, env=env, capture_output=True, text=True)
    wasm = Path(tmp) / 'wasm/nome.wasm'
    if r.returncode != 0 or not wasm.exists():
        sys.exit('FAIL nome.wasm did not build:\n' + r.stdout + r.stderr)
    return wasm


def copy(src, dst):
    if not src.exists(): sys.exit(f'FAIL missing {src}')
    dst.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(src, dst)


def notices_page(out, licences):
    items = '\n'.join(f'<li><a href="{html.escape(p)}">{html.escape(p)}</a></li>' for p in licences)
    (out / 'notices.html').write_text(f'''<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>nome playground: licences</title><link rel="stylesheet" href="style.css"></head>
<body><header><h1>Licences</h1></header><main>
<p>nome is MIT-licensed. The playground ships nome's WebAssembly module and JavaScript SDK, and the fourteen faces of
<code>@3sln/nome-fonts</code> (Arimo, Tinos and Cousine under Apache-2.0; STIX Two Math and Noto Sans Symbols 2 under the
SIL Open Font License 1.1), unmodified. Their licences and notices:</p>
<ul>
{items}
</ul>
<p><a href="./">Back to the playground</a></p>
</main></body></html>
''')


def stage(out, wasm):
    if out.exists(): shutil.rmtree(out)
    out.mkdir(parents=True)
    for f in ['index.html', 'style.css', 'app.js', 'worker.js']:
        copy(ROOT / 'demo' / f, out / f)
    for f in sorted((ROOT / 'demo/examples').glob('*.html')):
        copy(f, out / 'examples' / f.name)
    for name in ['invoice', 'report']:
        copy(ROOT / f'examples/{name}/index.html', out / f'examples/{name}.html')
    # every example app.js names is staged, and nothing it names is missing
    named = re.findall(r"file: '([^']+)'", (ROOT / 'demo/app.js').read_text())
    missing = [n for n in named if not (out / 'examples' / n).exists()]
    if not named or missing: sys.exit(f'FAIL demo/app.js names examples that are not staged: {missing or "none named"}')
    copy(wasm, out / 'nome.wasm')
    sdk = (ROOT / 'sdk/js/nome.mjs').read_text()
    if 'export const version = "0.0.0-dev";' not in sdk: sys.exit('FAIL sdk/js/nome.mjs has no version placeholder to stamp')
    (out / 'sdk/js').mkdir(parents=True)
    (out / 'sdk/js/nome.mjs').write_text(sdk.replace('export const version = "0.0.0-dev";', f'export const version = "{version()}";'))
    fonts = ROOT / 'sdk/fonts'
    # The licence texts go out as .txt: a browser shows them, and the documentation site's Jekyll leaves them alone (it turns any .md into a page).
    copy(fonts / 'index.mjs', out / 'sdk/fonts/index.mjs')
    copy(fonts / 'THIRD_PARTY_NOTICES.md', out / 'sdk/fonts/THIRD_PARTY_NOTICES.txt')
    for f in sorted((fonts / 'fonts').iterdir()):
        copy(f, out / 'sdk/fonts/fonts' / f.name)
    for f in sorted((fonts / 'licenses').iterdir()):
        copy(f, out / 'sdk/fonts/licenses' / f.name)
    copy(ROOT / 'LICENSE', out / 'LICENSE.txt')
    copy(ROOT / 'THIRD_PARTY_NOTICES.md', out / 'THIRD_PARTY_NOTICES.txt')
    notices_page(out, ['LICENSE.txt', 'THIRD_PARTY_NOTICES.txt', 'sdk/fonts/THIRD_PARTY_NOTICES.txt'] +
                 [f'sdk/fonts/licenses/{f.name}' for f in sorted((fonts / 'licenses').iterdir())])

    files = sorted(p for p in out.rglob('*') if p.is_file())
    rel = lambda p: p.relative_to(out).as_posix()
    commit = subprocess.run(['git', 'rev-parse', 'HEAD'], cwd=ROOT, capture_output=True, text=True).stdout.strip() or None
    (out / 'build.json').write_text(json.dumps({
        'nome': {'version': version(), 'commit': commit, 'module': 'nome.wasm (serial, wasm32-unknown-unknown)'},
        'files': {rel(p): {'size': p.stat().st_size, 'sha256': hashlib.sha256(p.read_bytes()).hexdigest()} for p in files},
    }, indent=2) + '\n')

    sizes = {'site': sum(p.stat().st_size for p in out.rglob('*') if p.is_file())}
    sizes['fonts'] = sum(p.stat().st_size for p in (out / 'sdk/fonts/fonts').iterdir())
    sizes['examples'] = sum(p.stat().st_size for p in (out / 'examples').iterdir())
    sizes['first'] = sizes['site'] - sizes['fonts'] - sizes['examples']
    print(f'demo site: {out} (nome {version()})')
    for k, label in [('first', 'first load (page, SDK, nome.wasm)'), ('fonts', 'bundled faces (loaded on use)'), ('examples', 'examples'), ('site', 'whole site')]:
        budget = f'  (budget {BUDGETS[k] / MiB:.2f} MiB)' if k in BUDGETS else ''
        print(f'  {label:<36} {sizes[k]:>10} bytes  {sizes[k] / MiB:6.2f} MiB{budget}')
    over = [f'{k} is {sizes[k] / MiB:.2f} MiB, over its budget of {BUDGETS[k] / MiB:.2f} MiB' for k in BUDGETS if sizes[k] > BUDGETS[k]]
    if over: sys.exit('FAIL ' + '; '.join(over))
    print('  ok   the playground stages within its size budgets')


def serve(out, port):
    import functools, http.server
    class Handler(http.server.SimpleHTTPRequestHandler):
        extensions_map = {**http.server.SimpleHTTPRequestHandler.extensions_map,
                          '.mjs': 'text/javascript', '.js': 'text/javascript', '.wasm': 'application/wasm'}
        def log_message(self, *args): pass
    return http.server.ThreadingHTTPServer(('127.0.0.1', port), functools.partial(Handler, directory=str(out)))


def chrome_binary():
    for c in [os.environ.get('NOME_CHROME', ''), '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
              '/Applications/Chromium.app/Contents/MacOS/Chromium', 'google-chrome', 'google-chrome-stable', 'chromium',
              'chromium-browser', 'chrome-headless-shell']:
        if c and shutil.which(c): return shutil.which(c)
    return None


def check(out):
    import threading, time
    binary, node = chrome_binary(), shutil.which('node')
    if not binary or not node:
        what = 'Chrome' if not binary else 'node'
        if os.environ.get('NOME_REQUIRE_TOOLS') == '1':
            print(f'  FAIL the playground check needs {what} (set NOME_CHROME)'); return 1
        print(f'  SKIP the playground check: no {what} (set NOME_CHROME)'); return 0
    server = serve(out, 0)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    origin = f'http://127.0.0.1:{server.server_address[1]}'
    with tempfile.TemporaryDirectory(prefix='nome-demo-chrome-') as profile:
        log = open(Path(profile) / 'chrome.log', 'wb')
        chrome = subprocess.Popen([binary, '--disable-features=MacAppCodeSignClone', '--headless=new', '--disable-gpu', '--no-sandbox',
                                   '--disable-background-networking', '--disable-component-update', '--no-first-run',
                                   '--no-default-browser-check', '--disable-sync', '--disable-extensions',
                                   '--remote-debugging-port=0', '--user-data-dir=' + profile, 'about:blank'], stdout=log, stderr=log)
        try:
            active = Path(profile) / 'DevToolsActivePort'
            for _ in range(300):
                if active.exists() and active.read_text().strip(): break
                if chrome.poll() is not None: break
                time.sleep(0.1)
            if not active.exists():
                print('  FAIL Chrome did not start:\n' + (Path(profile) / 'chrome.log').read_text(errors='replace')[-2000:]); return 1
            endpoint = 'http://127.0.0.1:' + active.read_text().splitlines()[0]
            r = subprocess.run([node, str(ROOT / 'tools/demo-check.mjs'), endpoint, origin + '/', str(out)], timeout=300)
            return r.returncode
        except subprocess.TimeoutExpired:
            print('  FAIL the playground check did not finish in 300 s'); return 1
        finally:
            chrome.terminate()
            try: chrome.wait(timeout=10)
            except subprocess.TimeoutExpired: chrome.kill(); chrome.wait()
            log.close()
            server.shutdown()


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--out', type=Path, default=ROOT / '.cache/demo/site')
    p.add_argument('--wasm', type=Path)
    p.add_argument('--check', action='store_true')
    p.add_argument('--serve', nargs='?', const=8080, type=int)
    a = p.parse_args()
    out = a.out.resolve()
    if a.wasm:
        stage(out, a.wasm.resolve())
    else:
        with tempfile.TemporaryDirectory(prefix='nome-demo-wasm-') as tmp:
            stage(out, build_wasm(tmp))
    sys.stdout.flush()
    if a.check:
        sys.exit(check(out))
    if a.serve is not None:
        server = serve(out, a.serve)
        print(f'  http://127.0.0.1:{server.server_address[1]}/')
        try: server.serve_forever()
        except KeyboardInterrupt: pass


if __name__ == '__main__': main()
