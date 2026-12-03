#!/usr/bin/env python3
"""Release operations, adapted from emon's tools/release/ops.clj (D886; nome D1459).

    bb release-ops prepare --version V --only LIST --event EVENT
        release.yml: the selected commit is on main, version.edn agrees with the
        input, `only` is a known list; decides run/retry and writes sha, version,
        run and retry to $GITHUB_OUTPUT.
    bb release-ops archive --dir IN --out OUT [--packs DIR]
        exactly the native archives (c, pod, cli x five targets) and, with
        --packs, every resource pack of release/packs.json, copied to OUT with
        SHA256SUMS.
    bb release-ops release --tag vV --sha SHA --notes FILE --dir DIR --only LIST [--dry-run]
        after verification: create (or reuse at the same commit) the tag and a
        PUBLISHED release with the notes and every asset. A tag is never moved.
    bb release-ops dart --dir DIR
        D1486 (emon ops.clj `dart`): from the checked release set in DIR, the
        stamped, publishable Dart package with the SHA-256 table of the C
        bundles (`bb dart --stamp --publishable --sums`), packed as
        nome-dart-V.tar.gz in DIR; SHA256SUMS is rewritten to list it.
    bb release-ops verdict --sha SHA --gates R --core R --has-gates B --base SHA [--dry-run]
        verify.yml's commit status nome/verified: success only when the gates
        and the core passed; a failure is described "NOT verified: ...", so no
        reader can take it for a pass (emon ops.clj `verdict`).
    bb release-ops pub-dispatch --tag vV --sha SHA [--dry-run]
        release-run.yml's `pub` job: the tag is at SHA and the published release
        carries nome-dart-V.tar.gz, then `gh workflow run pub.yml --ref vV`.
    bb release-ops pub-guard --tag vV [--wait-minutes N]
        pub.yml's guard: the ref is a version tag, version.edn agrees, HEAD is
        the tagged commit with a green nome/verified status, and the published
        release carries the Dart asset (polled every 30 s up to N minutes).
    bb release-ops summary --tag vV --results "job=result:outcome,..." [--dry-run]
        the pipeline's report; exits 1 unless every job succeeded or was skipped.

Every GitHub mutation is in `release`, and --dry-run only says what it would
do. Nothing here publishes a registry: that is `bb publish`.
"""
from pathlib import Path
import argparse, hashlib, json, os, re, shutil, subprocess, sys
from package import ROOT, version, run

REPO = os.environ.get('GITHUB_REPOSITORY') or '3sln/nome'
REGISTRIES = ['crates', 'npm', 'nuget', 'maven', 'go', 'pub']
TARGETS = ['x86_64-unknown-linux-gnu', 'aarch64-unknown-linux-gnu', 'x86_64-pc-windows-gnu', 'aarch64-apple-darwin', 'x86_64-apple-darwin']
STATUS = 'nome/verified'
SUMS = 'SHA256SUMS'


def git(*a): return subprocess.check_output(['git', *a], cwd=ROOT, text=True).strip()


def output(k, v):
    print(f'{k}={v}')
    if os.environ.get('GITHUB_OUTPUT'):
        with open(os.environ['GITHUB_OUTPUT'], 'a') as f: f.write(f'{k}={v}\n')


def gh(path, method='GET', body=None, optional=False):
    r = subprocess.run(['gh', 'api', path, '--method', method] + (['--input', '-'] if body is not None else []),
                       input=json.dumps(body) if body is not None else None, text=True, capture_output=True)
    if r.returncode:
        if optional and 'HTTP 404' in r.stderr: return None
        raise RuntimeError(r.stderr)
    return json.loads(r.stdout) if r.stdout else None


def find_release(tag, lookup=gh):
    # Like emon, list releases: the by-tag endpoint omits draft releases.
    page = 1
    while True:
        rows = lookup(f'repos/{REPO}/releases?per_page=100&page={page}')
        assert isinstance(rows, list), 'invalid release list'
        for row in rows:
            if row['tag_name'] == tag: return row
        if len(rows) < 100: return None
        page += 1


def remote_tag_sha(tag, lookup=gh):
    ref = lookup(f'repos/{REPO}/git/ref/tags/{tag}', optional=True)
    if not ref: return None
    obj = ref['object']
    if obj['type'] == 'tag': obj = lookup(f'repos/{REPO}/git/tags/{obj["sha"]}')['object']
    return obj['sha']


def verified(sha, lookup=gh):
    """Is the newest nome/verified status on sha a green one verify.yml wrote?"""
    rows = lookup(f'repos/{REPO}/commits/{sha}/statuses?per_page=100') or []
    st = next((r for r in rows if r.get('context') == STATUS), None)
    return bool(st and st.get('state') == 'success' and str(st.get('description', '')).startswith('verified:')
                and re.search(r'/actions/runs/\d+', str(st.get('target_url', ''))))


# ---------------------------------------------------------------------------------------------------- pure decisions
def prepare_decision(current, version_in, only, event, tag_sha, sha):
    """emon's prepare-decision: {'error': why} or {'run', 'version', 'sha', 'retry'}."""
    selected = set(only.split(',')) if only.strip() else set()
    known = {'assets', *REGISTRIES}
    if version_in.strip() and version_in != current: return {'error': 'input version must equal version.edn at the selected ref'}
    if only and (only != only.strip() or re.search(r'\s', only)): return {'error': 'only must not contain whitespace'}
    if not selected <= known: return {'error': 'only must be a comma list of ' + ','.join(['assets', *REGISTRIES])}
    if tag_sha and tag_sha != sha and event == 'workflow_dispatch' and selected and 'assets' not in selected:
        return {'run': True, 'version': current, 'sha': tag_sha, 'retry': True}
    if tag_sha and tag_sha != sha: return {'error': f'tag v{current} exists at another commit; never retarget it'}
    return {'run': not (event == 'push' and tag_sha), 'version': current, 'sha': sha, 'retry': False}


def release_decision(release, tag_sha, sha):
    if tag_sha and tag_sha != sha: return {'action': 'refuse', 'why': f'the tag exists at {tag_sha}, not at {sha}; a tag is never moved'}
    if release and release.get('target_commitish') != sha:
        return {'action': 'refuse', 'why': 'the existing release targets a different commit'}
    return {'action': 'reuse'} if release else {'action': 'create'}


def pack_names():
    return list(json.loads((ROOT / 'release/packs.json').read_text())['packs'])


def native_assets(v):
    # D1486 (emon): the C bundle is a .tar.gz on every target (the Dart build hook reads only that).
    return [f'nome-{host}-{v}-{t}' + ('.zip' if 'windows' in t and host != 'c' else '.tar.gz') for host in ['c', 'pod', 'cli'] for t in TARGETS]


def pack_assets(v):
    return [f'nome-pack-{name}-{v}.nomepack' for name in pack_names()]


def dart_asset(v): return f'nome-dart-{v}.tar.gz'


def expected_assets(v, dart=True):
    return sorted(native_assets(v) + pack_assets(v) + ([dart_asset(v)] if dart else []))


def sums_text(directory, names):
    return ''.join(hashlib.sha256((directory / n).read_bytes()).hexdigest() + '  ' + n + '\n' for n in sorted(names))


def check_dir(directory, v, dart=True):
    """The problems of an asset directory: missing or extra files, or a SHA256SUMS that does not hash them."""
    names = {p.name for p in directory.iterdir() if p.is_file()} if directory.is_dir() else set()
    want = set(expected_assets(v, dart))
    problems = [f'missing {n}' for n in sorted(want - names)] + [f'unexpected {n}' for n in sorted(names - want - {SUMS})]
    if SUMS not in names: problems.append('missing ' + SUMS)
    elif not problems and (directory / SUMS).read_text() != sums_text(directory, want): problems.append(SUMS + ' does not match the files')
    return problems


def bundle_entries(target):
    """What every C bundle must hold (emon's bundle-problems): the headers, both libraries, the licence."""
    shared = 'nome.dll' if 'windows' in target else 'libnome.dylib' if 'apple' in target else 'libnome.so'
    return ['nome.h', 'nome.hpp', 'libnome.a', shared, 'LICENSE', 'THIRD_PARTY_NOTICES.md']


def bundle_problems(path, v):
    import tarfile
    target = path.name[len(f'nome-c-{v}-'):-len('.tar.gz')]
    try:
        with tarfile.open(path) as t: names = set(t.getnames())
    except (tarfile.TarError, OSError) as e: return [f'{path.name}: not a .tar.gz ({e})']
    root = f'nome-c-{v}-{target}/'
    return [f'{path.name}: no {e}' for e in bundle_entries(target) if root + e not in names]


def verdict_decision(gates, core, has_gates, base):
    ok = (gates == 'success' or (gates == 'skipped' and has_gates == 'false')) and core == 'success'
    what = 'full gate map' if has_gates == 'true' else f'core only, no gate since {base[:7]}'
    return ('success', 'verified: ' + what) if ok else ('failure', f'NOT verified: gates={gates}, core={core}')


def tag_problems(tag, current):
    if not re.fullmatch(r'v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?', tag): return [f'{tag} is not a version tag vX.Y.Z']
    if tag != 'v' + current: return [f'version.edn at the tag is {current}, not {tag[1:]}']
    return []


def parse_results(s):
    rows = []
    for kv in s.split(','):
        if not kv.strip(): continue
        k, _, rest = kv.partition('=')
        r, _, d = rest.partition(':')
        rows.append((k, r, d or None))
    return rows


def summary_md(tag, rows, dry=False):
    ok = all(r in ('success', 'skipped') for _, r, _ in rows)
    out = [f'## Release {tag}' + (' (DRY RUN: nothing was published)' if dry else ''), '', '| Job | Result | Detail |', '|---|---|---|']
    for k, r, d in rows:
        shown = ('ok (dry run)' if dry else 'done') if r == 'success' else 'skipped' if r == 'skipped' else f'FAILED ({r})'
        out.append(f'| {k} | {shown} | {d or ""} |')
    out.append('')
    if ok:
        out.append(('Every check passed; a real release would publish ' if dry else 'Selected release steps completed for ') + tag
                   + '. A rerun is safe: a registry that has the version is skipped.')
    else:
        failed = [k for k, r, _ in rows if r not in ('success', 'skipped')]
        done = [k for k, r, _ in rows if k in REGISTRIES and r == 'success']
        out.append('**Release incomplete.** Failed: ' + ', '.join(failed) + '.')
        out.append(('Registry jobs completed: ' + ', '.join(done) + '.') if done else 'No registry job completed; read the logs before retrying.')
        out += ['', '1. Fix the cause in the failed job (a credential, a registry outage); a registry never accepts a version twice, so the tag stays.',
                '2. Re-run failed jobs, or `gh workflow run release.yml -f version=X -f only=REGISTRY -f dry_run=false`: each registry skips a version it has.',
                '3. A defect in the code is fixed by the next patch release, never by moving the tag (docs/releasing.md).']
    return '\n'.join(out) + '\n', ok


# ---------------------------------------------------------------------------------------------------- effects
def prepare(a):
    sha = git('rev-parse', 'HEAD')
    if subprocess.run(['git', 'merge-base', '--is-ancestor', sha, 'origin/main'], cwd=ROOT).returncode:
        sys.exit('release: the selected commit is not on main')
    current = version()
    d = prepare_decision(current, a.version, a.only, a.event, remote_tag_sha('v' + current), sha)
    if 'error' in d: sys.exit('release: ' + d['error'])
    if d['retry']:
        tagged = re.search(r':version "([^"]+)"', git('show', d['sha'] + ':version.edn'))[1]
        if tagged != current: sys.exit('release: version.edn at the selected ref differs from version.edn at the tag')
        if not verified(d['sha']): sys.exit(f'release: tag v{current} commit {d["sha"]} has no successful {STATUS} status')
    run('bb', 'version', '--check', 'v' + current)
    for k in ['sha', 'version', 'run', 'retry']: output(k, str(d[k]).lower() if isinstance(d[k], bool) else d[k])


def archive(a):
    v = version()
    files = [p for p in a.dir.rglob('*') if p.is_file() and p.name.endswith(('.tar.gz', '.zip'))]
    if a.packs: files += [p for p in a.packs.rglob('*.nomepack') if p.is_file()]
    names = [f.name for f in files]
    assert len(names) == len(set(names)), 'duplicate archive'
    want = native_assets(v) + (pack_assets(v) if a.packs else [])
    assert sorted(names) == sorted(want), f'missing {sorted(set(want) - set(names))} extra {sorted(set(names) - set(want))}'
    problems = [p for f in files if f.name.startswith(f'nome-c-{v}-') for p in bundle_problems(f, v)]
    assert not problems, 'C bundles: ' + '; '.join(problems)
    a.out.mkdir(parents=True, exist_ok=True)
    for f in files: shutil.copyfile(f, a.out / f.name)
    (a.out / SUMS).write_text(sums_text(a.out, names))
    print(f'ok {len(names)} release assets and {SUMS} in {a.out}')


def release(a):
    v = version()
    assert a.tag == 'v' + v and re.fullmatch(r'[0-9a-f]{40}', a.sha) and a.sha == git('rev-parse', 'HEAD'), \
        'release: the tag, version.edn and the checkout must name the requested release'
    if not verified(a.sha): sys.exit(f'release: {a.sha} has no successful {STATUS} status')
    assets = not a.only.strip() or 'assets' in a.only.split(',')
    rel, tag_sha = find_release(a.tag), remote_tag_sha(a.tag)
    d = release_decision(rel, tag_sha, a.sha)
    if d['action'] == 'refuse': sys.exit('release: ' + d['why'])
    if not assets:
        if not rel or not tag_sha or rel.get('draft'): sys.exit('release: registries alone need an existing published release; include assets')
        output('outcome', 'release exists'); return
    problems = check_dir(a.dir, v)
    if problems: sys.exit('release: the asset directory is not the release set:\n  ' + '\n  '.join(problems))
    paths = [a.dir / n for n in expected_assets(v) + [SUMS]]
    def act(what, f):
        if a.dry_run: print('  [dry run] would: ' + what)
        else: f()
    if not tag_sha:
        act(f'create tag {a.tag} at {a.sha}', lambda: gh(f'repos/{REPO}/git/refs', 'POST', {'ref': f'refs/tags/{a.tag}', 'sha': a.sha}))
    if rel:
        act(f'upload {len(paths)} assets to {a.tag} (--clobber)', lambda: run('gh', 'release', 'upload', a.tag, '--repo', REPO, '--clobber', *paths))
        if rel.get('draft'): act(f'publish the draft {a.tag}', lambda: gh(f'repos/{REPO}/releases/{rel["id"]}', 'PATCH', {'draft': False}))
    else:
        act(f'create the published release {a.tag} at {a.sha} with {len(paths)} assets',
            lambda: run('gh', 'release', 'create', a.tag, '--repo', REPO, '--verify-tag', '--target', a.sha, '--title', 'nome ' + a.tag,
                        '--notes-file', a.notes, *(['--prerelease'] if '-' in v else []), *paths))
    output('outcome', 'dry-run' if a.dry_run else 'release and assets ready')


def dart(a):
    import tarfile, tempfile
    v = version()
    sums = a.dir / SUMS
    if sums.exists():  # a rerun: the Dart line goes, the rest must be the release set
        sums.write_text(''.join(l for l in sums.read_text().splitlines(True) if not l.rstrip().endswith('  ' + dart_asset(v))))
    (a.dir / dart_asset(v)).unlink(missing_ok=True)
    problems = check_dir(a.dir, v, dart=False)
    if problems: sys.exit('dart: the asset directory is not the release set:\n  ' + '\n  '.join(problems))
    with tempfile.TemporaryDirectory(prefix='nome-dart-') as tmp:
        top = Path(tmp) / f'nome-dart-{v}'
        run(sys.executable, ROOT / 'tools/dart.py', '--stamp', top, '--publishable', '--sums', sums)
        with tarfile.open(a.dir / dart_asset(v), 'w:gz') as t:
            for p in sorted(top.rglob('*')):
                if p.is_file(): t.add(p, arcname=str(p.relative_to(tmp)))
    sums.write_text(sums_text(a.dir, expected_assets(v)))
    print(f'ok {dart_asset(v)} added to {SUMS}')


def verdict(a):
    state, desc = verdict_decision(a.gates, a.core, a.has_gates, a.base)
    url = f'{os.environ.get("GITHUB_SERVER_URL", "https://github.com")}/{REPO}/actions/runs/{os.environ.get("GITHUB_RUN_ID", "0")}'
    if a.dry_run: print(f'[dry run] would post {STATUS}={state} "{desc}" on {a.sha}')
    else: gh(f'repos/{REPO}/statuses/{a.sha}', 'POST', {'state': state, 'context': STATUS, 'description': desc, 'target_url': url})
    print(f'{STATUS}: {state} ({desc})')
    if state != 'success': sys.exit(1)


def release_has_dart(tag, v):
    rel = find_release(tag)
    return bool(rel and not rel.get('draft') and any(x.get('name') == dart_asset(v) for x in rel.get('assets', [])))


def pub_dispatch(a):
    v = version()
    if a.tag != 'v' + v or a.sha != git('rev-parse', 'HEAD'): sys.exit('pub: the tag, version.edn and the checkout must name the release')
    if a.dry_run:
        print(f'[dry run] would dispatch pub.yml on {a.tag} (the tag at {a.sha}, the release carrying {dart_asset(v)})'); output('outcome', 'dry-run'); return
    if remote_tag_sha(a.tag) != a.sha: sys.exit(f'pub: the tag {a.tag} is not at {a.sha}')
    if not release_has_dart(a.tag, v): sys.exit(f'pub: the published release {a.tag} does not carry {dart_asset(v)}')
    run('gh', 'workflow', 'run', 'pub.yml', '--repo', REPO, '--ref', a.tag)
    output('outcome', 'dispatched')


def pub_guard(a):
    import time
    v = version()
    problems = tag_problems(a.tag, v)
    head = git('rev-parse', 'HEAD')
    if not problems and git('rev-parse', f'refs/tags/{a.tag}^{{commit}}') != head: problems.append(f'HEAD {head} is not the commit {a.tag} names')
    if not problems and not verified(head): problems.append(f'{head} has no successful {STATUS} status')
    if problems: sys.exit('pub-guard: ' + '; '.join(problems))
    deadline = time.time() + 60 * a.wait_minutes
    while not release_has_dart(a.tag, v):
        if time.time() > deadline: sys.exit(f'pub-guard: the published release {a.tag} does not carry {dart_asset(v)} after {a.wait_minutes} minutes')
        print(f'waiting for {dart_asset(v)} on the published release {a.tag} ...', flush=True); time.sleep(30)
    print(f'ok {a.tag}: verified, and the release carries {dart_asset(v)}')


def summary(a):
    md, ok = summary_md(a.tag, parse_results(a.results), a.dry_run)
    print(md)
    if os.environ.get('GITHUB_STEP_SUMMARY'):
        with open(os.environ['GITHUB_STEP_SUMMARY'], 'a') as f: f.write(md)
    if not ok: sys.exit(1)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest='op', required=True)
    s = sub.add_parser('prepare'); s.add_argument('--version', default=''); s.add_argument('--only', default=''); s.add_argument('--event', required=True)
    s = sub.add_parser('archive'); s.add_argument('--dir', required=True, type=Path); s.add_argument('--out', required=True, type=Path); s.add_argument('--packs', type=Path)
    s = sub.add_parser('release'); s.add_argument('--tag', required=True); s.add_argument('--sha', required=True); s.add_argument('--notes', required=True, type=Path)
    s.add_argument('--dir', required=True, type=Path); s.add_argument('--only', default=''); s.add_argument('--dry-run', action='store_true')
    s = sub.add_parser('summary'); s.add_argument('--tag', required=True); s.add_argument('--results', required=True); s.add_argument('--dry-run', action='store_true')
    s = sub.add_parser('dart'); s.add_argument('--dir', required=True, type=Path)
    s = sub.add_parser('verdict'); s.add_argument('--sha', required=True); s.add_argument('--gates', required=True); s.add_argument('--core', required=True)
    s.add_argument('--has-gates', required=True); s.add_argument('--base', default='none'); s.add_argument('--dry-run', action='store_true')
    s = sub.add_parser('pub-dispatch'); s.add_argument('--tag', required=True); s.add_argument('--sha', required=True); s.add_argument('--dry-run', action='store_true')
    s = sub.add_parser('pub-guard'); s.add_argument('--tag', required=True); s.add_argument('--wait-minutes', type=int, default=30)
    a = p.parse_args()
    {'prepare': prepare, 'archive': archive, 'release': release, 'summary': summary, 'dart': dart, 'verdict': verdict,
     'pub-dispatch': pub_dispatch, 'pub-guard': pub_guard}[a.op](a)


if __name__ == '__main__': main()
