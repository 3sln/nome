#!/usr/bin/env python3
"""THE PROJECT WEBSITE (D2002, after emon's tools/deck/build.clj): the deck in deck/ (@3sln/deck: Markdown cards and live <deck-demo>s), built into
a static site. It replaces D1459's Jekyll site (tools/site.py) and D1597's playground page (demo/).

    bb deck [--out DIR] [--wasm FILE] [--runtime DIR | --no-runtime] [--check] [--smoke] [--serve [PORT]]
    bb deck --self-test

  (default)      npm ci --prefix deck when its lockfile changed; `bb demo --out deck/runtime` (nome.wasm, the SDK, the faces, the examples);
                 deck-build of a stage (.deck-stage/) that holds deck/ plus the reference cards made from docs/*.md and docs/guide/*.md (their
                 links rewritten: a doc that is a card becomes `?c=`, any other repository file its GitHub URL, a link to nothing a FAIL),
                 into deck/out; then the repository's example invoice and report, and the redirects of the old site's URLs (stub pages and a 404
                 handler). --out DIR copies deck/out there.
  --wasm FILE    passed to `bb demo`: use this nome.wasm instead of building it
  --runtime DIR  use a runtime `bb demo` already staged there
  --no-runtime   stage no runtime (the cards, the deck data and the redirects only; the demos need it, the static check does not)
  --check        the static check, no browser: every card has a unique slug and a title, every `?c=` link and every redirect names a card,
                 every <deck-demo src> exists, every example a demo names is in deck/examples (or is the invoice or report), no stray
                 .md/.html outside cards/ turns into a card, every doc link resolves, the manifest lists every card, no card holds the
                 `<version>` placeholder. The cheap sweep runs `bb deck --no-runtime --check`.
  --smoke        serve the built site and drive the playground card in headless Chrome (tools/demo-check.mjs): its PDFs are the bytes Node's SDK
                 renders from the same runtime, a refusal reaches the card with its kind and code, the size and title controls reach the PDF,
                 the optional packs load lazily, nothing leaves the origin, and the old /demo/ and /docs/guide/cli.html URLs land on their
                 cards. NOT a gate (it needs Chrome and the runtime); without Chrome or node it SKIPs (FAILs under NOME_REQUIRE_TOOLS=1).
  --serve        serve the built site at http://127.0.0.1:8080/ (or PORT), as GitHub Pages would
  --self-test    plant each static failure in a copy of the deck and check it is caught
"""
from pathlib import Path
import argparse, functools, http.server, json, os, re, shutil, subprocess, sys, tempfile, threading, time

ROOT = Path(__file__).resolve().parents[1]
DECK = ROOT / 'deck'
OUT = DECK / 'out'
STAGE = ROOT / '.deck-stage'
BLOB = 'https://github.com/3sln/nome/blob/main/'
TREE = 'https://github.com/3sln/nome/tree/main/'
# The adopter documents that become reference cards (docs/agent-brief.md and docs/testing-architecture.md are contributor notes; docs/research/ is
# the project's history, linked on GitHub).
EXCLUDED = {'docs/agent-brief.md', 'docs/testing-architecture.md'}
# The repository's examples served at their old site paths (/examples/invoice/index.html, .../output.pdf).
SERVED_EXAMPLES = ['examples/invoice/index.html', 'examples/invoice/output.pdf', 'examples/report/index.html', 'examples/report/output.pdf']
LINK = re.compile(r'(\]\()([^)\s]+)((?:\s+"[^"]*")?\))')
REF = re.compile(r'^(\s*\[[^\]]+\]:\s*)(\S+)(.*)$', re.M)


def fail(*m):
    print('FAIL', *m, flush=True)
    sys.exit(1)


def version():
    return re.fullmatch(r'\{:version "([^"]+)"\}\s*', (ROOT / 'version.edn').read_text())[1]


# ------------------------------------------------------------------------------------------------ the reference cards (docs/ as cards)
def doc_sources():
    """{repository path: card slug} for the documents that become cards."""
    docs = {f'docs/{p.name}': f'docs/{p.stem}' for p in sorted((ROOT / 'docs').glob('*.md')) if f'docs/{p.name}' not in EXCLUDED}
    docs.update({f'docs/guide/{p.name}': f'guide/{p.stem}' for p in sorted((ROOT / 'docs/guide').glob('*.md'))})
    docs['docs/snippets/README.md'] = 'docs/snippets'
    return docs


def rewrite(rel, text, cards, problems):
    """A document's relative links, as a card's: a doc that is a card -> ?c=slug, README -> the introduction, a served example -> its site path,
    any other repository file -> GitHub; a link to nothing is a problem. Links inside fenced code are left alone."""
    base = (ROOT / rel).parent

    def fix(target):
        if re.match(r'^[a-z][a-z0-9+.-]*:', target, re.I) or target.startswith('#') or target.startswith('/') or target.startswith('?'):
            return target
        path, _, anchor = target.partition('#')
        resolved = (base / path).resolve()
        try:
            repo = resolved.relative_to(ROOT).as_posix()
        except ValueError:
            problems.append(f'{rel}: {target} leaves the repository'); return target
        if not resolved.exists():
            problems.append(f'{rel}: {target} does not exist'); return target
        suffix = '#' + anchor if anchor else ''
        if repo in cards: return f'?c={cards[repo]}{suffix}'
        if repo == 'README.md': return '?c=introduction'
        if repo in SERVED_EXAMPLES: return '/' + repo
        return (TREE if resolved.is_dir() else BLOB) + repo + suffix

    out, fence = [], None
    for chunk in re.split(r'(^```.*$|^~~~.*$)', text, flags=re.M):
        if re.match(r'^(```|~~~)', chunk):
            mark = chunk[:3]
            fence = None if fence == mark else (fence or mark)
            out.append(chunk)
        elif fence:
            out.append(chunk)
        else:
            chunk = LINK.sub(lambda m: m[1] + fix(m[2]) + m[3], chunk)
            out.append(REF.sub(lambda m: m[1] + fix(m[2]) + m[3], chunk))
    return ''.join(out)


def summary(text):
    for para in re.split(r'\n\s*\n', re.sub(r'(?s)<!--.*?-->', '', text)):
        p = para.strip()
        if not p or p[0] in '#|`<>-*[!' or p.startswith('```'): continue
        s = re.sub(r'\[([^\]]*)\]\([^)]*\)', r'\1', ' '.join(p.split()))
        s = re.sub(r'[*`]', '', s)
        m = re.match(r'(.+?[.:])(\s|$)', s)
        s = m[1] if m else s
        return s if len(s) <= 180 else s[:177].rsplit(' ', 1)[0] + '…'
    return ''


def doc_cards(dest, problems):
    """Write the reference cards under dest (a stage's cards/)."""
    cards = doc_sources()
    v = version()
    for rel, slug in cards.items():
        text = (ROOT / rel).read_text().replace('<version>', v)
        m = re.search(r'^#\s+(.+)$', text, re.M)
        if not m: problems.append(f'{rel}: no title heading'); continue
        title = m[1].strip()
        tags = ['guide'] if slug.startswith('guide/') else ['reference']
        body = rewrite(rel, text, cards, problems)
        front = f'---\ntitle: {json.dumps(title)}\nsummary: {json.dumps(summary(text[m.end():]))}\ntags: {json.dumps(tags)}\nslug: {slug}\n---\n\n'
        f = dest / (slug + '.md')
        f.parent.mkdir(parents=True, exist_ok=True)
        f.write_text(front + f'<!-- Made by `bb deck` from {rel}: edit that file, not this card. -->\n\n' + body)
    return cards


# ------------------------------------------------------------------------------------------------ the old site's URLs
# Every page D1459's Jekyll site published (/docs/x.html, /docs/guide/x.html, the README at /, the licences) and D1597's playground (/demo/) lands on
# the card or file that replaced it. A target with a scheme is a URL; one starting / is a site path; anything else is a card slug.
def redirects():
    pages = {'demo': 'demos/playground', 'demo/notices': '/runtime/notices.html', 'index': 'introduction',
             'LICENSE': BLOB + 'LICENSE', 'THIRD_PARTY_NOTICES': BLOB + 'THIRD_PARTY_NOTICES.md'}
    for rel, slug in doc_sources().items():
        pages[rel[:-3]] = slug
    return pages


def stub(target):
    url = target if re.match(r'^[a-z]+:|^/', target) else '/?c=' + target
    canonical = url if url.startswith('http') else 'https://nome.3sln.com' + url
    return ('<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Moved</title><meta name="robots" content="noindex">'
            f'<link rel="canonical" href="{canonical}"><meta http-equiv="refresh" content="0; url={url}"></head>'
            f'<body><p>This page moved to <a href="{url}">{url}</a>.</p></body></html>\n')


def not_found(rs):
    # GitHub Pages serves 404.html for any path it has no file for: the old pages' sub-paths and their .html spellings
    targets = {p: (t if re.match(r'^[a-z]+:|^/', t) else '/?c=' + t) for p, t in rs.items()}
    return ('<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Not found</title><meta name="robots" content="noindex"><script>\n'
            f'const pages = {json.dumps(targets)};\n'
            "const p = location.pathname.replace(/^\\/+|\\/+$/g, '').replace(/\\/index\\.html$/, '').replace(/\\.html$/, '');\n"
            "let q = p; while (q && !(q in pages)) q = q.replace(/\\/?[^/]*$/, ''); if (q) location.replace(pages[q]);\n"
            '</script></head><body><p>Not found. The <a href="/">nome documentation and demos</a> start here.</p></body></html>\n')


def write_redirects(out):
    rs = redirects()
    for p, target in rs.items():
        if p == 'index': continue  # / is the deck itself
        for f in [out / p / 'index.html', out / (p + '.html')]:
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_text(stub(target))
    (out / '404.html').write_text(not_found(rs))
    (out / '.nojekyll').write_text('')
    print(f'  ok   {len(rs) - 1} redirects of the old site\'s pages and a 404 handler')


# ------------------------------------------------------------------------------------------------ the static check
def front_matter(s):
    m = re.match(r'(?s)\A---\n(.*?)\n---\n', s)
    return m[1] if m else None


def check_static(root, out=None, doc_problems=()):
    """Problems found in a stage (deck/ plus the reference cards) and its build: a list of strings, empty when sound."""
    problems = list(doc_problems)
    cards = sorted((root / 'cards').rglob('*.md'))
    rel = lambda p: p.relative_to(root).as_posix()
    slugs = {}
    for c in cards:
        fm = front_matter(c.read_text())
        m = fm and re.search(r'(?m)^slug:\s*(\S+)', fm)
        if not m: problems.append(f'{rel(c)}: no slug in its front matter'); continue
        slugs.setdefault(m[1], []).append(rel(c))
    for s, files in sorted(slugs.items()):
        if len(files) > 1: problems.append(f'slug {s} is used by {len(files)} cards: {", ".join(files)}')
    known = set(slugs)
    for c in cards:
        t = c.read_text()
        if not re.search(r'(?m)^# ', t): problems.append(f'{rel(c)}: no title heading')
        prose = re.sub(r'(?ms)^(```|~~~).*?^\1', '', t)
        for target in re.findall(r'\(\?c=([^)&#\s]+)', prose):
            if target not in known: problems.append(f'{rel(c)}: links ?c={target}, which is no card')
        for src in re.findall(r'<deck-demo[^>]*\ssrc="([^"]+)"', t):
            if not (root / src.lstrip('/')).is_file(): problems.append(f'{rel(c)}: <deck-demo src="{src}"> does not exist')
        if '<version>' in prose: problems.append(f'{rel(c)}: still holds the <version> placeholder')
    staged = {p.name for p in (root / 'examples').glob('*.html')} | {'invoice.html', 'report.html'}
    for d in sorted((root / 'demos').rglob('*.js')):
        for name in re.findall(r"(?:file: |example: |example\()'([^']+\.html)'", d.read_text()):
            if name not in staged: problems.append(f'{rel(d)}: names the example {name}, which is not in deck/examples')
    for f in sorted(list(root.rglob('*.md')) + list(root.rglob('*.html'))):
        r = rel(f)
        if not re.match(r'^(cards/|node_modules/|out/|runtime/|examples/)', r):
            problems.append(f'{r}: an .md or .html file outside cards/ would become a card')
    for p, target in sorted(redirects().items()):
        if not re.match(r'^[a-z]+:|^/', target) and target not in known:
            problems.append(f'the redirect of /{p} names {target}, which is no card')
    if out is not None:
        m = out / 'deck-manifest.json'
        if not m.exists(): problems.append(f'{m} is missing: the deck did not build')
        else:
            listed = {c.get('slug') for c in json.loads(m.read_text()).get('cards', [])}
            for s in sorted(known - listed): problems.append(f'card {s} is not in {m}')
        for p in ['404.html', 'demo/index.html', 'docs/guide/cli.html', 'examples/invoice/output.pdf', 'assets/mark.svg', 'worker/nome-worker.js', 'demos/playground.js']:
            if not (out / p).exists(): problems.append(f'{out}/{p} is missing')
    return problems


def report(problems, what):
    if problems:
        for p in problems: print('  FAIL', p)
        fail(f'{len(problems)} problem(s) in {what}')
    print('  ok  ', what)


# ------------------------------------------------------------------------------------------------ build
def deps_current():
    try:
        lock = json.loads((DECK / 'package-lock.json').read_text())
        installed = json.loads((DECK / 'node_modules/.package-lock.json').read_text())
        return all(k == '' or v.get('version') == installed['packages'].get(k, {}).get('version') for k, v in lock['packages'].items())
    except (OSError, ValueError, KeyError):
        return False


def tools_missing(*names):
    return [n for n in names if not shutil.which(n)]


def stage_deck(runtime, problems):
    """.deck-stage/: deck/ (cards, demos, worker, assets, examples, config), the reference cards, links to deck's node_modules and the runtime."""
    shutil.rmtree(STAGE, ignore_errors=True)
    STAGE.mkdir()
    for f in DECK.iterdir():
        if f.name in ('node_modules', 'out', 'runtime'): continue
        (shutil.copytree if f.is_dir() else shutil.copyfile)(f, STAGE / f.name)
    (STAGE / 'node_modules').symlink_to(DECK / 'node_modules')
    if runtime: (STAGE / 'runtime').symlink_to(Path(runtime).resolve())
    v = version()
    for c in (STAGE / 'cards').rglob('*.md'):  # D1486: tracked docs and cards write the placeholder `<version>`; the site shows version.edn's
        c.write_text(c.read_text().replace('<version>', v))
    doc_cards(STAGE / 'cards', problems)


def build(runtime, problems):
    stage_deck(runtime, problems)
    r = subprocess.run([str(STAGE / 'node_modules/.bin/deck-build')], cwd=STAGE, capture_output=True, text=True)
    if r.returncode != 0: fail('deck-build exited', r.returncode, '\n' + r.stdout[-3000:] + r.stderr[-3000:])
    shutil.rmtree(OUT, ignore_errors=True)
    shutil.move(str(STAGE / 'out'), OUT)
    for rel in SERVED_EXAMPLES:
        (OUT / rel).parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(ROOT / rel, OUT / rel)
    write_redirects(OUT)
    print(f'  ok   built {OUT.relative_to(ROOT)} ({version()})')


# ------------------------------------------------------------------------------------------------ serve and smoke
def serve(out, port):
    class Handler(http.server.SimpleHTTPRequestHandler):
        extensions_map = {**http.server.SimpleHTTPRequestHandler.extensions_map,
                          '.mjs': 'text/javascript', '.js': 'text/javascript', '.wasm': 'application/wasm', '.md': 'text/markdown; charset=utf-8'}
        def log_message(self, *args): pass
        def send_error(self, code, message=None, explain=None):
            nf = Path(out) / '404.html'
            if code == 404 and nf.exists():
                body = nf.read_bytes()
                self.send_response(404); self.send_header('Content-Type', 'text/html; charset=utf-8'); self.send_header('Content-Length', str(len(body))); self.end_headers()
                self.wfile.write(body)
            else: super().send_error(code, message, explain)
    return http.server.ThreadingHTTPServer(('127.0.0.1', port), functools.partial(Handler, directory=str(out)))


def chrome_binary():
    for c in [os.environ.get('NOME_CHROME', ''), '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
              '/Applications/Chromium.app/Contents/MacOS/Chromium', 'google-chrome', 'google-chrome-stable', 'chromium',
              'chromium-browser', 'chrome-headless-shell']:
        if c and shutil.which(c): return shutil.which(c)
    return None


def skip_or_fail(what):
    if os.environ.get('NOME_REQUIRE_TOOLS') == '1':
        print(f'  FAIL the playground check needs {what}'); return 1
    print(f'  SKIP the playground check: no {what}'); return 0


def smoke(out):
    binary, node = chrome_binary(), shutil.which('node')
    if not binary or not node: return skip_or_fail('Chrome (set NOME_CHROME)' if not binary else 'node')
    if not (out / 'runtime/nome.wasm').exists(): fail('--smoke needs the runtime (drop --no-runtime)')
    server = serve(out, 0)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    origin = f'http://127.0.0.1:{server.server_address[1]}'
    with tempfile.TemporaryDirectory(prefix='nome-deck-chrome-') as profile:
        log = open(Path(profile) / 'chrome.log', 'wb')
        chrome = subprocess.Popen([binary, '--disable-features=MacAppCodeSignClone', '--headless=new', '--disable-gpu', '--no-sandbox',
                                   '--disable-background-networking', '--disable-component-update', '--no-first-run',
                                   '--no-default-browser-check', '--disable-sync', '--disable-extensions', '--window-size=1500,1100',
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
            env = dict(os.environ, NOME_DEMO_REDIRECTS=json.dumps([['demo/', 'c=demos/playground'], ['docs/guide/cli.html', 'c=guide/cli'],
                                                                   ['docs/settings', 'c=docs/settings'], ['docs/guide/go/extra', 'c=guide/go']]))
            # A backstop only (D1718): demo-check.mjs fails a stall itself in 240 s, and a check that is only slow is not cut off by a total.
            r = subprocess.run([node, str(ROOT / 'tools/demo-check.mjs'), endpoint, origin + '/?c=demos/playground', str(out / 'runtime')], timeout=1200, env=env)
            return r.returncode
        except subprocess.TimeoutExpired:
            print('  FAIL the playground check did not finish in 1200 s'); return 1
        finally:
            chrome.terminate()
            try: chrome.wait(timeout=10)
            except subprocess.TimeoutExpired: chrome.kill(); chrome.wait()
            log.close()
            server.shutdown()


def ensure_deps():
    if deps_current(): return True
    if tools_missing('npm'): return False
    r = subprocess.run(['npm', 'ci', '--prefix', str(DECK), '--no-audit', '--no-fund'], cwd=ROOT)
    if r.returncode != 0: fail('npm ci --prefix deck exited', r.returncode)
    return True


def smoke_runtime(runtime):
    """`bb demo --check`: the deck built around a runtime `bb demo` staged, and its playground card driven in headless Chrome."""
    if not ensure_deps(): return skip_or_fail('npm (the deck\'s dependencies)')
    problems = []
    build(runtime, problems)
    shutil.rmtree(STAGE, ignore_errors=True)
    if problems: report(problems, 'the reference cards')
    return smoke(OUT)


# ------------------------------------------------------------------------------------------------ self-test
def self_test():
    tmp = Path(tempfile.mkdtemp(prefix='nome-deck-selftest-'))
    def fresh():
        shutil.rmtree(tmp); tmp.mkdir()
        for d in ['cards', 'demos', 'worker', 'assets', 'examples']: shutil.copytree(DECK / d, tmp / d)
        for c in (tmp / 'cards').rglob('*.md'): c.write_text(c.read_text().replace('<version>', version()))
        ps = []
        doc_cards(tmp / 'cards', ps)
        return ps
    def case(what, pattern, plant):
        ps = fresh()
        planted = plant()
        ps += planted if isinstance(planted, list) else []
        ps = check_static(tmp, None, ps)
        if any(re.search(pattern, p) for p in ps): print('  ok   caught:', what)
        else: fail(f'self-test: {what} was not caught; problems: {ps!r}')
    clean = check_static(tmp, None, fresh())
    if clean: fail(f'self-test: the clean copy has problems: {clean!r}')
    append = lambda f, s: (lambda: (f.open('a').write(s), None)[1])
    case('a link to no card', r'links \?c=nowhere', append(tmp / 'cards/introduction.md', '\nSee [x](?c=nowhere).\n'))
    case('a demo module that does not exist', r'deck-demo src="/demos/missing.js"', append(tmp / 'cards/introduction.md', '\n<deck-demo id="m" src="/demos/missing.js"></deck-demo>\n'))
    case('a duplicate slug', r'slug introduction is used by 2', lambda: shutil.copyfile(tmp / 'cards/introduction.md', tmp / 'cards/introduction-copy.md'))
    case('a card without a slug', r'stray.md: no slug', lambda: (tmp / 'cards/stray.md').write_text('---\ntitle: Stray\n---\n\n# Stray\n'))
    case('a stray HTML file that would become a card', r'assets/x.html: an .md or .html', lambda: (tmp / 'assets/x.html').write_text('<p>x</p>'))
    case('a redirect to a removed card', r'redirect of /demo names demos/playground', lambda: (tmp / 'cards/demos/playground.md').unlink())
    case('a demo naming an example that is not there', r"names the example showcase.html", lambda: (tmp / 'examples/showcase.html').unlink())
    case('an unstamped version placeholder', r'introduction.md: still holds the <version>', append(tmp / 'cards/introduction.md', '\nnome <version>\n'))
    def dead_doc_link():
        ps = []
        rewrite('docs/guide/go.md', '[gone](../nowhere.md)\n', doc_sources(), ps)
        return ps
    case('a doc linking to nothing', r'docs/guide/go.md: ../nowhere.md does not exist', dead_doc_link)
    shutil.rmtree(tmp)
    print('  ok   deck self-test: every planted failure is caught')


# ------------------------------------------------------------------------------------------------ main
def main():
    sys.stdout.reconfigure(line_buffering=True)
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--out', type=Path)
    p.add_argument('--wasm', type=Path)
    p.add_argument('--runtime', type=Path)
    p.add_argument('--no-runtime', action='store_true')
    p.add_argument('--check', action='store_true')
    p.add_argument('--smoke', action='store_true')
    p.add_argument('--serve', nargs='?', const=8080, type=int)
    p.add_argument('--self-test', action='store_true')
    a = p.parse_args()
    if a.self_test: return self_test()
    if not ensure_deps():
        if os.environ.get('NOME_REQUIRE_TOOLS') == '1': fail('npm is needed to install the deck\'s dependencies (deck/package-lock.json)')
        print('SKIP the deck: no npm to install its dependencies (deck/package-lock.json)'); return
    runtime = None
    if a.no_runtime: print('SKIP runtime -- --no-runtime (the demos need `bb demo --out deck/runtime`)')
    elif a.runtime: runtime = a.runtime.resolve()
    else:
        cmd = [sys.executable, str(ROOT / 'tools/demo.py'), '--out', str(DECK / 'runtime')] + (['--wasm', str(a.wasm.resolve())] if a.wasm else [])
        if subprocess.run(cmd, cwd=ROOT).returncode != 0: fail('bb demo did not stage the runtime')
        runtime = DECK / 'runtime'
    problems = []
    build(runtime, problems)
    if a.check: report(check_static(STAGE, OUT, problems), "the deck's cards, links, demos, examples and redirects")
    elif problems: report(problems, 'the reference cards')
    shutil.rmtree(STAGE, ignore_errors=True)
    if a.smoke and smoke(OUT): sys.exit(1)
    if a.out:
        shutil.rmtree(a.out, ignore_errors=True); shutil.copytree(OUT, a.out, symlinks=False); print('  ok   copied to', a.out)
    if a.serve is not None:
        server = serve(OUT, a.serve)
        print(f'  http://127.0.0.1:{server.server_address[1]}/')
        try: server.serve_forever()
        except KeyboardInterrupt: pass


if __name__ == '__main__': main()
