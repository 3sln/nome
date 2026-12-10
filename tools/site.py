#!/usr/bin/env python3
"""Assemble the GitHub Pages site (D1459, after emon's `bb site`).

    bb site --out DIR [--check] [--no-demo] [--demo-wasm FILE]

DIR receives README.md as index.md, the adopter documents (docs/*.md but the
agent brief and the testing architecture), the language guides, the snippet
index, LICENSE and THIRD_PARTY_NOTICES.md, and the example invoice and report
(HTML and PDF), at their repository paths, each Markdown page with Jekyll
front matter. pages.yml renders it with GitHub's Jekyll action; nothing here
needs Ruby. A relative link to a file that is on the site stays relative (to
index.md for README.md); a link to any other file of the repository becomes
its URL on GitHub; a link to nothing is an error, and --check exits 1 on one.
Links inside fenced code are left alone. DIR is emptied first.

The browser playground (D1597, `bb demo`) is staged at DIR/demo/, around
--demo-wasm or a module `kin/scripts/wasm --build-only` builds; --check also
drives it in headless Chrome (`bb demo --check`). --no-demo leaves it out.
DIR/CNAME names the custom domain the site is served at.
"""
from pathlib import Path
import argparse, json, re, shutil, subprocess, sys

ROOT = Path(__file__).resolve().parents[1]
BLOB = 'https://github.com/3sln/nome/blob/main/'
TREE = 'https://github.com/3sln/nome/tree/main/'
DOMAIN = 'nome.3sln.me'  # the owner's CNAME to 3sln.github.io (D1597); Settings > Pages > Custom domain names it too
EXCLUDED = {'docs/agent-brief.md', 'docs/testing-architecture.md'}
LINK = re.compile(r'(\]\()([^)\s]+)((?:\s+"[^"]*")?\))')
REF = re.compile(r'^(\s*\[[^\]]+\]:\s*)(\S+)(.*)$', re.M)


def pages():
    md = ['README.md', 'LICENSE', 'THIRD_PARTY_NOTICES.md', 'docs/snippets/README.md']
    md += sorted(str(p.relative_to(ROOT)) for p in (ROOT / 'docs').glob('*.md'))
    md += sorted(str(p.relative_to(ROOT)) for p in (ROOT / 'docs/guide').glob('*.md'))
    other = sorted(str(p.relative_to(ROOT)) for p in (ROOT / 'examples').rglob('*') if p.is_file())
    return [p for p in md if p not in EXCLUDED], other


def site_path(rel):
    return 'index.md' if rel == 'README.md' else 'LICENSE.md' if rel == 'LICENSE' else rel


def rewrite(rel, text, on_site, problems):
    base = (ROOT / rel).parent

    def fix(target):
        if re.match(r'^[a-z][a-z0-9+.-]*:', target, re.I) or target.startswith('#') or target.startswith('/'):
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
        if repo in on_site:
            here = Path(site_path(rel)).parent
            there = Path(site_path(repo))
            return Path(*(['..'] * len(here.parts)), there).as_posix() + suffix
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


def title(rel, text):
    m = re.search(r'^#\s+(.+)$', text, re.M)
    return m[1].strip() if m else Path(rel).stem


def build(out):
    md, other = pages()
    on_site = set(md) | set(other)
    problems = []
    if out.exists(): shutil.rmtree(out)
    out.mkdir(parents=True)
    (out / '_config.yml').write_text('title: nome\n'
                                     'description: Deterministic HTML and CSS paged media to PDF, in Go, Rust, Java, C#, WebAssembly and C\n'
                                     'markdown: kramdown\nkramdown:\n  input: GFM\n  hard_wrap: false\n'
                                     'plugins: [jekyll-relative-links]\nrelative_links:\n  enabled: true\n')
    for rel in md:
        text = (ROOT / rel).read_text()
        if rel == 'LICENSE': text = '# Licence\n\n```text\n' + text + '```\n'
        # D1486 (emon): tracked docs keep the stable placeholder `<version>`; the site shows version.edn's version
        text = text.replace('<version>', re.fullmatch(r'\{:version "([^"]+)"\}\s*', (ROOT / 'version.edn').read_text())[1])
        body = rewrite(rel, text, on_site, problems)
        dst = out / site_path(rel)
        dst.parent.mkdir(parents=True, exist_ok=True)
        # Liquid would read `{{` and `{%` in a page (CSS and code samples): the body is raw.
        assert '{% endraw %}' not in body, rel
        dst.write_text(f'---\nlayout: default\ntitle: {json.dumps(title(rel, text))}\n---\n\n{{% raw %}}\n' + body + '\n{% endraw %}\n')
    for rel in other:
        dst = out / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(ROOT / rel, dst)
    return md, other, problems


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument('--out', type=Path, required=True)
    p.add_argument('--check', action='store_true')
    p.add_argument('--no-demo', action='store_true')
    p.add_argument('--demo-wasm', type=Path)
    a = p.parse_args()
    out = a.out.resolve()
    md, other, problems = build(out)
    (out / 'CNAME').write_text(DOMAIN + '\n')
    for x in problems: print('FAIL', x)
    print(f'{"ok" if not problems else "FAIL"} site: {len(md)} pages and {len(other)} example files in {a.out}', flush=True)
    demo = 0
    if not a.no_demo:
        cmd = [sys.executable, str(ROOT / 'tools/demo.py'), '--out', str(out / 'demo')]
        if a.demo_wasm: cmd += ['--wasm', str(a.demo_wasm.resolve())]
        if a.check: cmd += ['--check']
        demo = subprocess.run(cmd, cwd=ROOT).returncode
    if (problems or demo) and a.check: sys.exit(1)
    if demo: sys.exit(demo)


if __name__ == '__main__': main()
