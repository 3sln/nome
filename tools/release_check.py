#!/usr/bin/env python3
"""Release tooling laws: exercise real parsers, snapshots, manifests and argv.
The expensive installed-artefact proof is bb package-check, not mocked here.
"""
from pathlib import Path
import importlib.util, json, re, subprocess, tempfile
ROOT=Path(__file__).resolve().parents[1]
def module(name):
    spec=importlib.util.spec_from_file_location(name,ROOT/f'tools/{name}.py');m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m);return m

def main():
    api=module('api_diff');notes=module('release_notes');pkg=module('package');policy=module('release_policy');ops=module('release_ops')
    n=0
    def law(label,yes):
        nonlocal n
        assert yes,label;n+=1;print('ok',label)
    law('0.x patch requires API and byte identity',policy.transition('0.1.1','0.1.0')=='patch')
    law('0.x minor may change API and bytes',policy.transition('0.2.0','0.1.9')=='minor')
    for current,old in [('0.1.0','0.1.0'),('0.1.0','0.2.0')]:
        try:policy.transition(current,old);refused=False
        except AssertionError:refused=True
        law('non-increasing version refused '+current+'/'+old,refused)
    pages=[]
    draft={'tag_name':'v0.1.0','draft':True,'id':123}
    def lookup(path):
        pages.append(path)
        return [{'tag_name':'old'+str(i)} for i in range(100)] if path.endswith('page=1') else [draft]
    law('draft pagination finds existing draft before create',ops.find_release('v0.1.0',lookup)==draft and len(pages)==2)
    law('missing release returns absence only after successful list',ops.find_release('missing',lambda _:[]) is None)
    law('ROADMAP rows are parsed, unticked rows excluded',notes.decisions('| [x] | D1197 | RELEASE | prose |\n| [ ] | D1198 | PARKED | p |\n')=={'D1197':'RELEASE'})
    cl='# Changelog\n\n## 0.2.0\n\nTwo.\n\n## 0.1.0\n\nOne.\n'
    law('release notes lead with the version\'s CHANGELOG section',notes.section(cl,'0.1.0')=='One.\n\n' and notes.section(cl,'0.2.0')=='Two.\n\n' and notes.section(cl,'0.3.0')=='')
    later=notes.render('0.2.0','v0.1.0',cl,{'D10':'TEN','D9':'NINE','D2':'OLD'},{'D2':'OLD'})
    law('later notes list new rows in number order',later.index('Two.')<later.index('- D9: NINE')<later.index('- D10: TEN') and 'OLD' not in later)
    law('first-release notes list no rows','- D' not in notes.render('0.1.0','',cl,{'D1':'ONE'},{}))
    law('the 0.1.0 CHANGELOG section exists',notes.section((ROOT/'CHANGELOG.md').read_text(),'0.1.0')!='')
    # D1533: npm provenance refuses a package whose repository is not the workflow's;
    # the nine font packs' generated manifests had none.
    # D1595: emon's form, `git+https` with the package's directory.
    repo='git+https://github.com/3sln/nome.git'
    tracked={p:json.loads((ROOT/p).read_text()) for p in ['sdk/js/package.json','sdk/fonts/package.json','sdk/hyphenation/package.json']}
    law('every tracked npm manifest names the repository',all(m.get('repository',{}).get('url')==repo and m['repository'].get('directory')==str(Path(p).parent) for p,m in tracked.items()))
    spec=importlib.util.spec_from_file_location('fontpacks',ROOT/'sdk/font-packs/prepare.py');fp=importlib.util.module_from_spec(spec);spec.loader.exec_module(fp)
    fp.read_asset=lambda pin,cache,name:b'x'
    packs=json.loads((ROOT/'release/font-packs.json').read_text())['packs']
    with tempfile.TemporaryDirectory() as tmp:
        dirs=[fp.prepare(k,row,None,Path(tmp),None) for k,row in packs.items()]
        made=[json.loads((d/'package.json').read_text()) for d in dirs]
        pack_docs=all((d/'README.md').read_text().startswith('# @3sln/nome-fonts-') and (d/'LICENSE').read_text()==(ROOT/'LICENSE').read_text() for d in dirs)
    law('every font pack manifest names the repository',len(made)==9 and all(m.get('repository',{}).get('url')==repo for m in made))
    # D1595 (owner decision 2026-12-10: "derive the package details from ../emon"): emon's
    # npm fields -- author (the handle and its GitHub URL, no email), homepage #readme,
    # bugs, public access -- on all twelve packages.
    every=list(tracked.values())+made
    law('every npm manifest carries emon\'s author, homepage, bugs and public access',len(every)==12 and all(
        m.get('author')=='raystubbs (https://github.com/raystubbs)' and '@' not in m['author'] and m.get('homepage')=='https://github.com/3sln/nome#readme'
        and m.get('bugs')=={'url':'https://github.com/3sln/nome/issues'} and m.get('publishConfig')=={'access':'public'} for m in every))
    # SPDX expressions of what each package holds (emon's @3sln/pdfium-wasm form), never `SEE LICENSE IN`.
    font_ids=list(dict.fromkeys(re.findall(r':license "([^"]+)"',(ROOT/'release/fonts.edn').read_text())))
    law('@3sln/nome-fonts: MIT (index.mjs) AND each bundled font\'s licence, in release/fonts.edn order',
        tracked['sdk/fonts/package.json']['license']==' AND '.join(['MIT']+font_ids)=='MIT AND Apache-2.0 AND OFL-1.1')
    hyph=tracked['sdk/hyphenation/package.json']['license'];hp=(ROOT/'sdk/hyphenation/prepare.py').read_text()
    # each licence the ten bundled dictionaries are taken under, with its notice group (test/hyphen/README.md)
    groups={'MIT':'MIT','BSD-3-Clause':'Portuguese','LPPL-1.2+':'Swedish','LPPL-1.0+':'Turkish','MPL-1.1':'Hungarian'}
    law('@3sln/nome-hyphenation: MIT AND the five licences its patterns are used under, each with its notice',
        hyph.split(' AND ')==list(groups) and all(f"'{g}'" in hp and (ROOT/f'release/hyphenation/Hyphenation-{g}.txt').is_file() for g in groups.values()))
    law('the font packs: MIT (index.mjs, font.css) AND OFL-1.1 (the face)',all(m['license']=='MIT AND OFL-1.1' for m in made))
    law('no npm manifest says SEE LICENSE IN',all('SEE LICENSE' not in m['license'] for m in every))
    law('every sidecar npm package has its own README and nome\'s LICENSE',pack_docs
        and all((ROOT/p).with_name('README.md').read_text().startswith('# '+m['name']+'\n') and {'README.md','LICENSE'}<=set(m['files'])
                for p,m in tracked.items() if p!='sdk/js/package.json')
        and "put(ROOT/'sdk/fonts/README.md',stage/'README.md')" in (ROOT/'tools/package.py').read_text() and "with_name('README.md')" in hp)
    # Maven Central's requirements of a POM, emon's tools/package.clj list (D542 there).
    pom=(ROOT/'release/pkg/java/pom.xml').read_text()
    law('pom.xml: Central\'s fields, emon\'s developer, organization and scm',all(re.search(r,pom) for r in [
        r'<groupId>com\.3sln</groupId>',r'<artifactId>nome</artifactId>',r'<name>nome</name>',r'<description>[^<]{20,}</description>',
        r'<url>https://github\.com/3sln/nome</url>',r'<licenses>\s*<license>\s*<name>MIT License</name>\s*<url>[^<]+</url>',
        r'<organization>\s*<name>3sln</name>\s*<url>https://github\.com/3sln</url>\s*</organization>',
        r'<developers>\s*<developer>\s*<id>raystubbs</id>\s*<name>raystubbs</name>\s*<url>https://github\.com/raystubbs</url>\s*<organization>3sln</organization>',
        r'<scm>\s*<connection>scm:git:https://github\.com/3sln/nome\.git</connection>\s*<developerConnection>scm:git:ssh://git@github\.com/3sln/nome\.git</developerConnection>\s*<url>https://github\.com/3sln/nome</url>',
        r'<issueManagement>\s*<system>GitHub</system>']) and '<email>' not in pom)
    proj=(ROOT/'release/pkg/csharp/Nome.csproj').read_text()
    law('Nome.csproj: emon\'s NuGet fields (Authors, Company, MIT expression, README, repository); no icon yet',all(f'<{k}>{v}</{k}>' in proj for k,v in [
        ('Authors','raystubbs'),('Company','3sln'),('PackageLicenseExpression','MIT'),('PackageReadmeFile','README.md'),
        ('PackageProjectUrl','https://github.com/3sln/nome'),('RepositoryUrl','https://github.com/3sln/nome'),('RepositoryType','git'),
        ('PublishRepositoryUrl','true'),('Copyright','Copyright (c) 2026 3sln')]) and 'PackageIcon' not in proj)
    crate=(ROOT/'release/pkg/rust/Cargo.toml').read_text()
    law('Cargo.toml: emon\'s crate fields',all(l in crate.splitlines() for l in [
        'license = "MIT"','repository = "https://github.com/3sln/nome"','homepage = "https://github.com/3sln/nome"',
        'documentation = "https://docs.rs/nome"','readme = "README.md"','authors = ["raystubbs (https://github.com/raystubbs)"]']))
    pub=(ROOT/'host/dart/nome/pubspec.yaml').read_text()
    law('pubspec.yaml: emon\'s repository form (the package\'s tree)','\nrepository: https://github.com/3sln/nome/tree/main/host/dart/nome\n' in pub)
    for path,before,after in [
      ('host/rust/src/nome.rs','pub fn render(&self, source: &str) -> Vec<u8> { 0 }','pub fn render(&self, source: &[u8]) -> Vec<u8> { 0 }'),
      ('host/go/nome/document.go','func (e *Engine) Render(s string) []byte { return nil }','func (e *Engine) Render(s []byte) []byte { return nil }'),
      ('host/java/nome/Engine.java','public byte[] render(String s) { return null; }','public byte[] render(byte[] s) { return null; }'),
      ('host/csharp/Nome/Engine.cs','public byte[] Render(string s) { return null; }','public byte[] Render(byte[] s) { return null; }'),
      ('host/c/nome.h','const char *nome_version(void);','char *nome_version(void);'),
      ('sdk/js/nome.d.ts','export function load(b: Uint8Array): Engine;','export function load(b: string): Engine;')]:
        law(path+' type changes alter surface',api.extract(path,before)!=api.extract(path,after))
        law(path+' removals alter surface',api.extract(path,before)!=api.extract(path,''))
    law('public Rust struct fields are frozen',api.extract('x.rs','pub struct Medium { pub inline: i32 }')!=api.extract('x.rs','pub struct Medium { pub inline: i64 }'))
    law('Rust trait callback types are frozen',api.extract('x.rs','pub trait Provider { fn acquire(&self, key: &str) -> i32; }')!=api.extract('x.rs','pub trait Provider { fn acquire(&self, key: &[u8]) -> i32; }'))
    law('implicit Java interface methods are frozen',api.extract('x.java','public interface Expander { String expand(String s); }')!=api.extract('x.java','public interface Expander { String expand(byte[] s); }'))
    law('Go exported fields are frozen',api.extract('x.go','type Medium struct { Inline int32 }')!=api.extract('x.go','type Medium struct { Inline int64 }'))
    law('Dart public signatures are frozen, bodies and private names are not',api.extract('x.dart','class A { Uint8List render(String h) { return x; } }')!=api.extract('x.dart','class A { Uint8List render(List<int> h) { return x; } }')
        and api.extract('x.dart','class A { void f() { a(); } void _g() {} }')==api.extract('x.dart','class A { void f() { b(); } void _h() {} }') and api.extract('x.dart','void f({int a = 1}) {}')!=api.extract('x.dart','void f({int a = 2}) {}'))
    law('private Rust bodies do not change the API',api.extract('x.rs','pub fn f() -> i32 { 1 }')==api.extract('x.rs','pub fn f() -> i32 { 2 }'))
    law('comment URLs are not stripped from strings',api.clean('pub const URL: &str = "http://x"; // ignored').strip()=='pub const URL: &str = "http://x";')
    law('public surface snapshot exists',json.loads((ROOT/'api/surface.json').read_text())==api.surface())
    # Validate the reviewed workflow boundaries without contacting GitHub.
    workflows=ROOT/'.github/workflows'
    for path in [*workflows.glob('*.yml'), ROOT/'.github/actions/setup/action.yml']:
        subprocess.run(['bb','-e','(require (quote [clj-yaml.core :as y])) (do (y/parse-string (slurp (first *command-line-args*))) nil)',str(path)],check=True)
    # D1459: the emon-shaped release flow. Nothing publishes without the owner's switch or dry_run=false.
    wf={p.name:p.read_text() for p in workflows.glob('*.yml')}
    law('the retired bump/draft/publish workflows are gone',not {'bump.yml','draft.yml','publish.yml'}&set(wf))
    law('a version.edn push releases only once NOME_RELEASE_ON_PUSH is true',"paths: [version.edn]" in wf['release.yml'] and "if: github.event_name != 'push' || vars.NOME_RELEASE_ON_PUSH == 'true'" in wf['release.yml'])
    law('a dispatched release is a dry run by default',"dry_run:\n        description: 'Run release checks and builds; publish nothing'\n        type: boolean\n        default: true" in wf['release.yml'])
    law('only a dispatch can ask for a dry run; a push never does',"dry_run: ${{ github.event_name == 'workflow_dispatch' && inputs.dry_run || false }}" in wf['release.yml'])
    run_wf=wf['release-run.yml']
    law('the pipeline derives one dry-run flag',"DRY_FLAG: ${{ inputs.dry_run && '--dry-run' || '' }}" in run_wf)
    pubs=re.findall(r'(?m)^ +(?:run: )?bb (?:publish \w+|release-ops release|release-ops pub-dispatch) .*',run_wf)
    law('five registries, the release step and the pub dispatch, each passing the flag',len(pubs)==7 and all(x.endswith('${DRY_FLAG:+"$DRY_FLAG"}') for x in pubs))
    law('no other workflow publishes or creates a release, except pub.yml publishing to pub.dev',all(not re.search(r'bb (publish \w|release-ops release)',t) for n,t in wf.items() if n not in ('release-run.yml','pub.yml'))
        and re.findall(r'(?m)^ +run: (bb publish \w+)',wf['pub.yml'])==['bb publish pub'])
    # D1486: pub.yml, emon's: a tag ref only, the verified-status guard before the publish, OIDC and no stored secret
    pub=wf['pub.yml']
    law('pub.yml runs only on a tag and is never cancelled',"if: ${{ github.event.deleted != true && github.ref_type == 'tag' }}" in pub and 'cancel-in-progress: false' in pub and "tags:\n      - 'v*'" in pub)
    law('pub.yml guards (verified status, the Dart asset) before it publishes',0<pub.index('run: bb release-ops pub-guard')<pub.index('run: bb publish pub') and 'id-token: write' in pub and 'secrets.' not in pub)
    law('the release grants the pub dispatch actions: write and makes the Dart tree',"actions: write" in wf['release.yml'] and 'bb release-ops dart --dir' in run_wf)
    law('the release path pins every action by commit',all(re.search(r'@[0-9a-f]{40}',u) for n in ['release.yml','release-run.yml','pub.yml','native.yml','packs.yml','verify.yml']
        for u in re.findall(r'(?m)^ +(?:- )?uses: ([^\s]+)',wf[n]) if not u.startswith('./') and not u.startswith('dtolnay/')))
    law('verify posts its verdict through release-ops verdict, even after a failed plan',"bb release-ops verdict" in wf['verify.yml'] and "if: always() && needs.plan.outputs.on_main == 'true'" in wf['verify.yml'])
    law('a failed verification is never described as verified',ops.verdict_decision('failure','success','true','a')[1].startswith('NOT verified')
        and ops.verdict_decision('success','success','true','a')==('success','verified: full gate map') and ops.verdict_decision('skipped','success','false','abcdef123')[0]=='success'
        and ops.verdict_decision('plan-failed','skipped','true','none')[0]=='failure')
    law('pub-guard: only a version tag naming version.edn',ops.tag_problems('v0.1.0','0.1.0')==[] and ops.tag_problems('main','0.1.0') and ops.tag_problems('v0.2.0','0.1.0') and ops.tag_problems('v0.1.0-rc.1','0.1.0-rc.1')==[])
    law('NuGet login only on a real release',"if: ${{ !inputs.dry_run }}\n        uses: NuGet/login" in run_wf)
    law('the release verifies in full first','uses: ./.github/workflows/verify.yml\n    with:\n      sha: ${{ inputs.sha }}\n      mode: full' in run_wf)
    law('emon secret names',all(k in run_wf for k in ['secrets.CARGO_REGISTRY_TOKEN','secrets.MAVEN_CENTRAL_USERNAME','secrets.MAVEN_CENTRAL_PASSWORD','secrets.MAVEN_GPG_PRIVATE_KEY','secrets.MAVEN_GPG_PASSPHRASE','vars.NUGET_USER']) and 'NPM_TOKEN' not in run_wf)
    law('push verification opt-in',"vars.NOME_VERIFY_ON_PUSH == 'true'" in wf['verify.yml'])
    law('a Pages push deploys only once NOME_PAGES_ON_PUSH is true',"if: github.event_name != 'push' || vars.NOME_PAGES_ON_PUSH == 'true'\n    runs-on: ubuntu-24.04\n    permissions:\n      pages: write" in wf['pages.yml'])
    law('pull requests run the cheap sweep and call gates.yml for the heavy gates','bb ci cheap' in wf['pr.yml'] and 'uses: ./.github/workflows/gates.yml' in wf['pr.yml'])
    law('remote-gates still pushes ci-tmp branches to gates.yml','- "ci-tmp/**"' in wf['gates.yml'] and '.ci-gates' in wf['gates.yml'])
    law('no workflow but gates.yml runs on a ci-tmp push',all('ci-tmp' not in t for n,t in wf.items() if n!='gates.yml'))
    v='0.1.0'
    law('release assets: fifteen native archives, every resource pack and the Dart tree',len(ops.native_assets(v))==15 and len(ops.pack_assets(v))==len(json.loads((ROOT/'release/packs.json').read_text())['packs'])
        and len(ops.expected_assets(v))==len(set(ops.expected_assets(v)))==len(ops.expected_assets(v,dart=False))+1 and 'nome-dart-0.1.0.tar.gz' in ops.expected_assets(v))
    law('the C bundle is a .tar.gz on every target (the Dart hook reads only that)',all(a.endswith('.tar.gz') for a in ops.native_assets(v) if a.startswith('nome-c-')) and any(a.endswith('.zip') for a in ops.native_assets(v)))
    law('every C bundle must hold both libraries',all({'libnome.a','nome.h'}<=set(ops.bundle_entries(t)) and ('nome.dll' if 'windows' in t else 'libnome.dylib' if 'apple' in t else 'libnome.so') in ops.bundle_entries(t) for t in ops.TARGETS))
    # D1486 (emon D886): version.edn is the one source; every packaged template is stamped, and the inventory and the stamping agree
    inventory=set(subprocess.check_output(['bb','version','--paths'],cwd=ROOT,text=True).split())-{'version.edn','kin/scripts/unit','host/dart/nome/pubspec.yaml','host/dart/nome/lib/src/native_assets.g.dart'}
    law('package.py stamps exactly the inventory\'s packaged templates',inventory==pkg.TEMPLATES)
    law('a stamped copy carries version.edn, the tracked file the placeholder',all(pkg.PLACEHOLDER in (ROOT/f).read_text() for f in pkg.TEMPLATES) and pkg.stamp('v=0.0.0-dev')=='v='+pkg.version())
    subprocess.run(['bb','version','--check',pkg.version(),'--source-only'],cwd=ROOT,check=True)
    subprocess.run(['python3','tools/dart.py','--self-test'],cwd=ROOT,check=True)
    d=ops.prepare_decision
    law('prepare: a fresh version runs',d('0.1.0','','','push',None,'a')=={'run':True,'version':'0.1.0','sha':'a','retry':False})
    law('prepare: a push whose tag exists at the same commit plans nothing',d('0.1.0','','','push','a','a')['run'] is False)
    law('prepare: the input version must equal version.edn','error' in d('0.1.0','0.2.0','','workflow_dispatch',None,'a'))
    law('prepare: pub is a registry',d('0.1.0','','pub','workflow_dispatch',None,'a')['run'] is True)
    law('prepare: unknown registries and whitespace are refused','error' in d('0.1.0','','npm,docker','workflow_dispatch',None,'a') and 'error' in d('0.1.0','','npm, go','workflow_dispatch',None,'a'))
    law('prepare: a tag elsewhere is never retargeted','error' in d('0.1.0','','','workflow_dispatch','b','a'))
    law('prepare: a registry-only dispatch retries the tagged commit',d('0.1.0','','npm,nuget','workflow_dispatch','b','a')=={'run':True,'version':'0.1.0','sha':'b','retry':True})
    r=ops.release_decision
    law('release: create, reuse at the same commit, refuse a moved tag or a retargeted release',r(None,None,'a')['action']=='create' and r({'target_commitish':'a'},'a','a')['action']=='reuse'
        and r(None,'b','a')['action']=='refuse' and r({'target_commitish':'b'},None,'a')['action']=='refuse')
    md,ok=ops.summary_md('v0.1.0',ops.parse_results('verify=success,assets=success:dry-run,npm=failure:,go=skipped:'),True)
    law('summary: a failed registry fails the release and is named',not ok and 'Failed: npm' in md and 'DRY RUN' in md)
    law('summary: success and skipped pass',ops.summary_md('v0.1.0',ops.parse_results('verify=success,go=skipped'))[1])
    with tempfile.TemporaryDirectory() as tmp:
        t=Path(tmp)
        for name in ops.expected_assets(v):(t/name).write_bytes(name.encode())
        law('asset check: a complete set without SHA256SUMS is refused',ops.check_dir(t,v)==['missing SHA256SUMS'])
        (t/'SHA256SUMS').write_text(ops.sums_text(t,ops.expected_assets(v)))
        law('asset check: the complete hashed set passes',ops.check_dir(t,v)==[])
        (t/ops.pack_assets(v)[0]).write_bytes(b'changed')
        law('asset check: a changed file no longer matches SHA256SUMS',ops.check_dir(t,v)==['SHA256SUMS does not match the files'])
        (t/ops.pack_assets(v)[0]).unlink()
        law('asset check: a missing pack is named',ops.check_dir(t,v)==['missing '+ops.pack_assets(v)[0]])
    subprocess.run(['bb','ci','--self-test'],cwd=ROOT,check=True)
    subprocess.run(['bb','ci','coverage'],cwd=ROOT,check=True)
    plan=json.loads(subprocess.check_output(['bb','ci','plan'],cwd=ROOT))
    law('docs plan forwards --check', [row['args'] for row in plan['include'] if row['gate']=='docs']==['--check'])
    subprocess.run(['bb','version','--self-test'],cwd=ROOT,check=True)
    subprocess.run(['bb','publish','--self-test'],cwd=ROOT,check=True)
    subprocess.run(['bb','release-verify','--self-test'],cwd=ROOT,check=True)
    print('ok release laws',n)
if __name__=='__main__':main()
