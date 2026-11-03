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
    law('private Rust bodies do not change the API',api.extract('x.rs','pub fn f() -> i32 { 1 }')==api.extract('x.rs','pub fn f() -> i32 { 2 }'))
    law('comment URLs are not stripped from strings',api.clean('pub const URL: &str = "http://x"; // ignored').strip()=='pub const URL: &str = "http://x";')
    law('public surface snapshot exists',json.loads((ROOT/'api/surface.json').read_text())==api.surface())
    # Validate the reviewed workflow boundaries without contacting GitHub.
    workflows=ROOT/'.github/workflows'
    for path in [*workflows.glob('*.yml'), ROOT/'.github/actions/setup/action.yml']:
        subprocess.run(['bb','-e','(require (quote [clj-yaml.core :as y])) (do (y/parse-string (slurp (first *command-line-args*))) nil)',str(path)],check=True)
    publish=(workflows/'publish.yml').read_text()
    law('manual publication always passes dry-run',"github.event_name == 'release' && ' ' || '--dry-run'" in publish)
    law('NuGet login is release-only',"if: github.event_name == 'release'\n        uses: NuGet/login" in publish)
    law('asset attachment is release-only',"if: github.event_name == 'release'\n    environment: release" in publish)
    law('push verification opt-in',"vars.NOME_VERIFY_ON_PUSH == 'true'" in (workflows/'verify.yml').read_text())
    law('draft has no push trigger','\n  push:' not in (workflows/'draft.yml').read_text())
    subprocess.run(['bb','ci','coverage'],cwd=ROOT,check=True)
    plan=json.loads(subprocess.check_output(['bb','ci','plan'],cwd=ROOT))
    law('docs plan forwards --check', [row['args'] for row in plan['include'] if row['gate']=='docs']==['--check'])
    subprocess.run(['bb','version','--self-test'],cwd=ROOT,check=True)
    subprocess.run(['bb','publish','--self-test'],cwd=ROOT,check=True)
    subprocess.run(['bb','release-verify','--self-test'],cwd=ROOT,check=True)
    print('ok release laws',n)
if __name__=='__main__':main()
