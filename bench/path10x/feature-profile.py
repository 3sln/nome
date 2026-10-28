#!/usr/bin/env python3
"""D1084 inclusive outermost named Kin timers in disposable Go/Rust builds.

feature-profile.py DRIVERS WORKLOADS OUTPUT
WORKLOADS is workloads.py's output. Build time is excluded. Three alternating
mixed/invoice samples per host; use uninstrumented compare.py for speed claims.
No production source or frozen driver is modified.
Append --binaries DIRECTORY to build only, for interleaving all frozen
versions through compare.py with profile=true tasks.
"""
import importlib.util
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

REPO = Path(__file__).resolve().parents[2]
FUNCTIONS = {
    'sheet': ['build'],
    'resolvesheet': ['rb-build'],
    'values': ['check-sheet'],
    'shorthand': ['sh-expand'],
    'csstokens': ['css-tokenize'],
    'cascadeloop': ['cw-sheet-texts', 'cw-sheet', 'cw-sheet-match', 'cw-cascade'],
    'substitute': ['su-fill'],
    'generated': ['gn-generate', 'gn-base'],
    'counterrules': ['cp-build'],
    'projloop': ['pj-project'],
    'textpass': ['tp-text-pass-inc'],
    'formlayout': ['fl-resolve'],
    'formpaint': ['fp-build'],
    'tagged': ['st-build'],
    'imagerender': ['ir-resolve'],
    'paintfill': ['pf-backgrounds', 'pf-borders', 'pf-radii', 'pf-lattices', 'pf-paint-boxes'],
    'emitloop': ['ep-tagged-paint-inputs', 'ep-pages', 'ep-tagged-page-tape'],
    'dlbuild': ['db-page-draw'],
    'filterpaint': ['fc-resolve'],
    'tablepaint': ['tp-paint-inputs'],
    'tablelayout': ['tl-prepare', 'tl-widths'],
}

RUST_TIMERS = r'''
use std::{cell::RefCell, collections::BTreeMap, time::Instant};
extern "C" { fn clock_gettime(clk: i32, tp: *mut [i64;2]) -> i32; }
fn cpu() -> f64 { let mut t=[0i64;2]; unsafe { assert_eq!(clock_gettime(12, &mut t),0); } t[0] as f64+t[1] as f64*1e-9 }
#[derive(Default)] struct Row { depth: u64, n: u64, cpu: f64, wall: f64 }
thread_local! { static ROWS: RefCell<BTreeMap<&'static str,Row>> = RefCell::new(BTreeMap::new()); }
pub struct Guard { name: &'static str, start: Option<(f64,Instant)> }
pub fn start(name: &'static str) -> Guard {
 let outer=ROWS.with(|rows| {let mut rows=rows.borrow_mut(); let r=rows.entry(name).or_default();r.depth+=1;r.depth==1});
 Guard { name, start: if outer {Some((cpu(),Instant::now()))} else {None} }
}
impl Drop for Guard { fn drop(&mut self) {
 let elapsed=self.start.map(|(c,w)| (cpu()-c,w.elapsed().as_secs_f64()));
 ROWS.with(|rows| {let mut rows=rows.borrow_mut();let r=rows.get_mut(self.name).unwrap();r.depth-=1;
 if let Some((c,w))=elapsed {r.n+=1;r.cpu+=c;r.wall+=w;} });
} }
pub fn dump() { ROWS.with(|rows| {for (k,r) in rows.borrow().iter() {eprintln!("PROFILE {} calls={} cpu={:.6} wall={:.6}",k,r.n,r.cpu,r.wall);} }); }
'''


def main():
    drivers, workloads, output = [Path(p).resolve() for p in sys.argv[1:4]]
    binaries = Path(sys.argv[5]).resolve() if len(sys.argv)==6 and sys.argv[4]=='--binaries' else None
    if binaries:
        binaries.mkdir(parents=True,exist_ok=True)
    assert shutil.disk_usage(REPO).free >= 10*1024**3, 'STOP disk floor'
    spec = importlib.util.spec_from_file_location('profile_d1084', REPO/'bench/path10x/profile.py')
    old = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(old)
    result = {'method': 'D1084 inclusive outermost named Kin functions; diagnostic instrumentation overhead', 'samples': []}
    env = dict(os.environ, GOCACHE=str(REPO/'.cache/go-build'), GOFLAGS='-trimpath')
    with tempfile.TemporaryDirectory(prefix='nome-feature-profile-') as scratch:
        work = Path(scratch)
        for host in ['go', 'rust']:
            print('Building diagnostic',host,'from',drivers,flush=True)
            folder = work/host
            shutil.copytree(drivers/'build'/host, folder)
            if host == 'go':
                harness = (REPO/'bench/path10x/smalldocsgo.go').read_text()
                harness = harness.replace('"fmt"', '"fmt"\n "nome/port"')
                harness = harness.replace('func main() {', 'func main() {\n defer port.ProfileDump()')
                (folder/'main.go').write_text(harness)
                (folder/'port/profile.go').write_text(old.TIMERS)
            else:
                harness = (REPO/'bench/path10x/smalldocs.rs').read_text()
                harness = harness.replace('mod nome;', 'mod profile;\nmod nome;')
                harness = harness.replace('    let t1 = cpu();', '    profile::dump();\n    let t1 = cpu();')
                (folder/'main.rs').write_text(harness)
                (folder/'profile.rs').write_text(RUST_TIMERS)
            present = []
            for module, names in FUNCTIONS.items():
                path = folder/(module+'/'+module+'.go' if host == 'go' else 'nome/'+module+'.rs')
                if not path.exists():
                    continue
                mapping = {(''.join(p.title() for p in n.split('-')) if host == 'go' else n.replace('-', '_')): n for n in names}
                # Private generated Go names have a lowercase first letter.
                if host == 'go':
                    mapping.update({k[0].lower()+k[1:]: v for k,v in list(mapping.items())})
                pattern = r'func (\w+)\([^\n]*\)[^\n]*\{' if host == 'go' else r'(?:pub )?fn (\w+)\([^\n]*\)[^\n]*\{'

                def insert(match):
                    name = mapping.get(match[1])
                    if name is None:
                        return match[0]
                    label = module+'.'+name
                    present.append(label)
                    timer = f'\n defer port.ProfileStart("{label}")()' if host == 'go' else f'\n let _profile_guard=crate::profile::start("{label}");'
                    return match[0]+timer

                path.write_text(re.sub(pattern, insert, path.read_text()))
            binary = work/(host+'-profile')
            if host == 'go':
                subprocess.run(['go','build','-o',str(binary),'.'],cwd=folder,env=env,check=True)
            else:
                flags = subprocess.check_output([REPO/'kin/scripts/driver','rustflags'],text=True).split()
                p = subprocess.run(['rustc','--edition','2021',*flags,'-o',str(binary),'main.rs'],cwd=folder,env=env,capture_output=True,text=True)
                if p.returncode:
                    raise RuntimeError(p.stderr[-6000:])
            assert present, 'No timer anchors found'
            if binaries:
                target = binaries/(host+'-profile')
                shutil.copy2(binary,target)
                result[host] = dict(binary=str(target),functions=present)
                output.write_text(json.dumps(result,indent=2)+'\n')
                continue
            for rep in range(3):
                for kind,count in ([('mixed',200),('invoices',100)] if rep%2==0 else [('invoices',100),('mixed',200)]):
                    p = subprocess.run([binary,workloads/kind,REPO/'test',str(count)],env=env,capture_output=True,text=True,check=True)
                    timers = {m[1]:dict(calls=int(m[2]),cpu=float(m[3]),wall=float(m[4])) for m in re.finditer(r'PROFILE (\S+) calls=(\d+) cpu=([\d.]+) wall=([\d.]+)',p.stderr)}
                    assert set(timers) <= set(present)
                    for label in present:
                        timers.setdefault(label,dict(calls=0,cpu=0.0,wall=0.0))
                    row = dict(host=host,workload=kind,rep=rep,timers=timers,totals=[l for l in p.stderr.splitlines() if '-oneprocess' in l])
                    result['samples'].append(row)
                    output.write_text(json.dumps(result,indent=2)+'\n')
                    print(host,kind,rep,row['totals'],flush=True)


if __name__ == '__main__':
    main()
