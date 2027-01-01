#!/usr/bin/env python3
"""Local artifact assembly and clean consumers, adapted from emon's tools/package.clj.
No registry writes. Staging trees are disposable, manifests are committed inputs.
"""
from pathlib import Path
import argparse, hashlib, json, os, re, shutil, subprocess, sys, tarfile, tempfile, zipfile
ROOT = Path(__file__).resolve().parents[1]
HOSTS = ['rust','go','java','csharp','js','fonts','hyphenation','font-packs','c','pod','cli','packs']
# D1459: font-packs downloads its nine pinned Noto faces (about 66 MB) unless
# .cache/font-packs-src holds them, so a host list left to default omits it;
# the release's npm job names it.
DEFAULT_HOSTS = [h for h in HOSTS if h!='font-packs']
MODULE = 'github.com/3sln/nome/go'
ENV = dict(os.environ, DOTNET_CLI_TELEMETRY_OPTOUT='1', DOTNET_NOLOGO='1',
           npm_config_audit='false', npm_config_fund='false', npm_config_update_notifier='false')
candidates = [os.environ.get('NOME_JDK'), os.environ.get('JAVA_HOME'), '/opt/homebrew/opt/openjdk']
JDK = next((Path(p) for p in candidates if p and (Path(p)/'bin/javac').is_file()), None)
if JDK is None: JDK = Path(shutil.which('javac') or '/missing').resolve().parents[1]
MAVEN = os.environ.get('NOME_MAVEN', shutil.which('mvn') or str(ROOT/'.cache/release-tools/apache-maven-3.9.9/bin/mvn'))
ENV['JAVA_HOME'] = str(JDK)
ENV['PATH'] = str(JDK/'bin') + os.pathsep + ENV['PATH']

def disk():
    if shutil.disk_usage(ROOT).free < 10*1024**3: raise RuntimeError('STOP: disk free below 10 GiB')

def run(*args, cwd=ROOT, env=None, capture=False):
    disk()
    cmd = [str(x) for x in args]
    print('+ ' + ' '.join(cmd), flush=True)
    r = subprocess.run(cmd, cwd=cwd, env=ENV | (env or {}), check=True,
                       stdout=subprocess.PIPE if capture else None, stderr=None)
    return r.stdout.decode() if capture else ''

def version(): return re.fullmatch(r'\{:version "([^"\n]+)"\}\s*', (ROOT/'version.edn').read_text())[1]
# D1486 (emon D886): tracked release fields hold this placeholder; every staged copy of a template
# carries version.edn's version instead (tools/version.clj's inventory, `bb version --check`).
PLACEHOLDER='0.0.0-dev'
TEMPLATES={'sdk/js/package.json','sdk/fonts/package.json','sdk/hyphenation/package.json','release/pkg/rust/Cargo.toml',
           'host/cli/Cargo.toml','host/cli/src/main.rs','host/c/src/lib.rs','host/pod/src/main.rs',
           'release/pkg/java/pom.xml','release/pkg/csharp/Nome.csproj',
           # D1536: each SDK's version accessor.
           'host/rust/src/nome.rs','host/go/nome/version.go','host/java/nome/PackageVersion.java',
           'host/csharp/Nome/PackageVersion.cs','sdk/js/nome.mjs'}
def stamp(s): return s.replace(PLACEHOLDER, version())
def template(src):
    try: return Path(src).resolve().relative_to(ROOT).as_posix() in TEMPLATES
    except ValueError: return False
def put(src, dst):
    dst.parent.mkdir(parents=True, exist_ok=True)
    if template(src): dst.write_text(stamp(Path(src).read_text()))
    else: shutil.copyfile(src, dst)
def text(dst, value):
    dst.parent.mkdir(parents=True, exist_ok=True); dst.write_text(value)
def source(p): return not re.search(r'(test|probe)$', p.stem, re.I)
def common(stage, include_hyphenation=True):
    for name in ['LICENSE','THIRD_PARTY_NOTICES.md']: put(ROOT/name, stage/name)
    put(ROOT/'release/pkg/README.md',stage/'README.md')
    put(ROOT/'release/fonts.edn',stage/'fonts.edn')
    shutil.copytree(ROOT/'release/licenses',stage/'licenses')
    # Keep source-repository links useful in installed standalone packages.
    p=stage/'THIRD_PARTY_NOTICES.md'
    notices=p.read_text().replace('(release/', '(')
    # The font-only archive carries the same notices as the pinned SDK layout.
    # The engine packages also carry the full notices for compiled patterns.
    if include_hyphenation:
        notices+='\n## Hyphenation data\n'
        for notice_path in sorted((ROOT/'release/hyphenation').glob('*.txt')):
            notices+='\n```text\n'+notice_path.read_text().rstrip()+'\n```\n'
        # Compiled shaping tables: Microsoft's USE category overrides and
        # invalid-cluster list, and HarfBuzz's OpenType language-tag table
        # (kin/ustable, kin/intable, kin/lttable).
        notices+='\n## Shaping data\n'
        for notice_path in sorted((ROOT/'release/shaping').glob('*.txt')):
            notices+='\n```text\n'+notice_path.read_text().rstrip()+'\n```\n'
    p.write_text(notices)
def fonts(stage): shutil.copytree(ROOT/'host/go/resources/fonts',stage)
def rust_tree(stage, facade=None, wasm=False):
    src=stage/'src';mods=sorted(p for p in (ROOT/'gen/rust/nome').glob('*.rs') if source(p))
    # WebAssembly is slim (B15): no bundled dictionaries, fetched instead.
    if wasm: mods=[p for p in mods if p.stem!='hyphdefaults']
    for p in mods: put(p,src/'nome'/p.name)
    for name in ['port.rs','resources.rs','nome.rs','fontbytes.inc']:
        put(ROOT/'host/rust/src'/name,src/('nome_api.rs' if name=='nome.rs' else name))
    if wasm:
        put(ROOT/'host/wasm/src/hyphenation.rs', src/'hyphenation.rs')
        put(ROOT/'host/wasm/src/threads.rs', src/'threads.rs')
    else:
        fonts(src/'fonts')
    # D1571: the port, the facade module (re-exported below) and the generated
    # modules stay `pub` -- the CLI and the C, pod and Wasm facades reach into
    # them -- but are hidden from the docs; only what the guide names is API.
    declarations='#![allow(dead_code, unused_mut, unused_variables, unused_parens)]\n#[doc(hidden)] pub mod port;\npub mod resources;\n#[doc(hidden)] pub mod nome_api;\n#[doc(hidden)] pub mod nome {\n'
    # The `slim` feature leaves the bundled dictionaries out (B15).
    declarations+=''.join(('#[cfg(not(feature = "slim"))] ' if p.stem=='hyphdefaults' else '')+'pub mod '+p.stem+';\n' for p in mods)+'}\n'
    if facade: declarations+=stamp((ROOT/facade).read_text())
    else: declarations+='pub use nome_api::*;\n'
    text(src/('main.rs' if facade and 'pod' in facade else 'lib.rs'),declarations)

def cli_tree(stage):
    # The CLI crate: its sources and the resource catalogue it embeds (B15).
    put(ROOT/'host/cli/Cargo.toml',stage/'Cargo.toml')
    for p in sorted((ROOT/'host/cli/src').glob('*.rs')):put(p,stage/'src'/p.name)
    put(ROOT/'release/resources.tsv',stage/'resources.tsv')
    # VT-107: the Vello raster backends, the CLI's `vello` feature (../raster-vello).
    vello=stage.parent/'raster-vello'
    put(ROOT/'host/raster-vello/Cargo.toml',vello/'Cargo.toml')
    for p in sorted((ROOT/'host/raster-vello/src').glob('*.rs')):put(p,vello/'src'/p.name)

def native_target(target):
    if target: return target
    return re.search(r'^host: (.+)$',run('rustc','-vV',capture=True),re.M)[1]

def archive(stage, out, name, target):
    dst=out/(name+('.zip' if 'windows' in target else '.tar.gz'))
    files=sorted(p for p in stage.rglob('*') if p.is_file())
    if dst.suffix=='.zip':
        with zipfile.ZipFile(dst,'w',zipfile.ZIP_DEFLATED) as z:
            for p in files: z.write(p,Path(name)/p.relative_to(stage))
    else:
        with tarfile.open(dst,'w:gz') as t:
            for p in files: t.add(p,arcname=str(Path(name)/p.relative_to(stage)))
    return [dst]

def build(host, dist, target=None):
    v=version();stage=dist/'stage'/host;out=dist/host
    if stage.exists(): shutil.rmtree(stage)
    stage.mkdir(parents=True);out.mkdir(parents=True,exist_ok=True)
    common(stage, include_hyphenation=host!='fonts')
    if host=='rust':
        rust_tree(stage);put(ROOT/'release/pkg/rust/Cargo.toml',stage/'Cargo.toml')
        run('cargo','package','--allow-dirty','--offline',cwd=stage)
        crate=stage/f'target/package/nome-{v}.crate';put(crate,out/crate.name)
        assert (out/crate.name).stat().st_size<=10*1024**2,'crates.io compressed size bound'
        return [out/crate.name]
    if host=='go':
        # stage/go/tree/go is also the tag-only publication tree consumed by emon's publisher.
        tree=stage/'tree/go';tree.mkdir(parents=True)
        common(tree);put(ROOT/'release/pkg/go/go.mod',tree/'go.mod')
        def rewrite(s):
            def ref(m):
                # D1571: `port` is internal too; only `resources` stays beside the root.
                name=m[1];suffix='' if name=='nome' else '/'+(name if name=='resources' else 'internal/'+name)
                return '"'+MODULE+suffix+'"'
            return re.sub(r'"nome/([^"\n]+)"',ref,s)
        for p in sorted((ROOT/'gen/go').glob('*/*.go')):
            if source(p):text(tree/'internal'/p.relative_to(ROOT/'gen/go'),rewrite(p.read_text()))
        for p in sorted((ROOT/'host/go').glob('*/*.go')):
            if p.name.endswith('_test.go') or p.name=='testport.go': continue
            rel=p.relative_to(ROOT/'host/go');rel=Path(*rel.parts[1:]) if rel.parts[0]=='nome' else (Path('internal',*rel.parts) if rel.parts[0]=='port' else rel)
            text(tree/rel,rewrite(stamp(p.read_text()) if template(p) else p.read_text()))
        # D1829: `port` keys its execution frames by goroutine with two assembly stubs.
        for p in sorted((ROOT/'host/go/port').glob('*.s')): text(tree/'internal'/'port'/p.name,p.read_text())
        fonts(tree/'resources/fonts');run('go','build','./...',cwd=tree);run('go','vet','.', './resources',cwd=tree)
        # B15: the slim variant is the same module built with `-tags nome_slim`.
        run('go','build','-tags','nome_slim','./...',cwd=tree)
        dst=out/f'nome-go-v{v}.zip'
        with zipfile.ZipFile(dst,'w',zipfile.ZIP_DEFLATED) as z:
            for p in sorted(tree.rglob('*')):
                if p.is_file():z.write(p,f'{MODULE}@v{v}/'+p.relative_to(tree).as_posix())
        return [dst]
    if host=='java':
        put(ROOT/'release/pkg/java/pom.xml',stage/'pom.xml')
        for base in ['gen/java/nome','host/java/nome']:
            for p in sorted((ROOT/base).glob('*.java')):
                if source(p):put(p,stage/'src/main/java/com/_3sln/nome'/p.name)
        fonts(stage/'src/main/resources/nome/fonts')
        for p in [stage/'LICENSE',stage/'THIRD_PARTY_NOTICES.md']:put(p,stage/'src/main/resources/META-INF'/p.name)
        shutil.copytree(stage/'licenses',stage/'src/main/resources/licenses')
        put(stage/'fonts.edn',stage/'src/main/resources/fonts.edn')
        # The real compiler-plugin invocation catches problems plain javac misses.
        run(MAVEN,'--batch-mode','--no-transfer-progress','verify',cwd=stage)
        if (out/'maven').exists():shutil.rmtree(out/'maven')
        repo=out/f'maven/com/3sln/nome/{v}';repo.mkdir(parents=True,exist_ok=True)
        artifacts=[]
        # B15: the `slim` classifier is the jar without `com._3sln.nome.Hyphdefaults`, the
        # bundled dictionaries, which the host finds by name.
        with zipfile.ZipFile(stage/f'target/nome-{v}.jar') as full, zipfile.ZipFile(stage/f'target/nome-{v}-slim.jar','w',zipfile.ZIP_DEFLATED) as slim:
            for info in full.infolist():
                if not re.fullmatch(r'com/_3sln/nome/Hyphdefaults(\$.*)?\.class',info.filename): slim.writestr(info,full.read(info.filename))
        for suffix in ['.jar','-slim.jar','-sources.jar','-javadoc.jar','.pom']:
            dst=repo/f'nome-{v}{suffix}';put(stage/('pom.xml' if suffix=='.pom' else f'target/nome-{v}{suffix}'),dst);artifacts.append(dst)
            if suffix=='.jar':
                with zipfile.ZipFile(dst) as jar:
                    assert 'Automatic-Module-Name: com._3sln.nome' in jar.read('META-INF/MANIFEST.MF').decode()
                    # D1571: the package was renamed and the generated classes are package-private.
                    assert 'com/_3sln/nome/Engine.class' in jar.namelist() and not any(n.startswith('nome/') and n.endswith('.class') for n in jar.namelist())
                    for font in (ROOT/'host/go/resources/fonts').glob('*.ttf'):
                        assert jar.read('nome/fonts/'+font.name)==font.read_bytes(),font.name
            for alg in ['md5','sha1','sha256']:text(Path(str(dst)+'.'+alg),hashlib.new(alg,dst.read_bytes()).hexdigest())
        dst=out/f'nome-{v}-bundle.zip'
        with zipfile.ZipFile(dst,'w',zipfile.ZIP_DEFLATED) as z:
            for p in sorted((out/'maven').rglob('*')):
                if p.is_file():z.write(p,p.relative_to(out/'maven'))
        return [dst]+artifacts
    if host=='csharp':
        put(ROOT/'release/pkg/csharp/Nome.csproj',stage/'Nome.csproj')
        for base in ['gen/csharp/Nome','host/csharp/Nome']:
            for p in sorted((ROOT/base).glob('*.cs')):
                if source(p):put(p,stage/'src'/('gen' if base.startswith('gen') else 'host')/p.name)
        fonts(stage/'fonts');run('dotnet','pack','-c','Release','--nologo','-v','quiet','-o',out,cwd=stage)
        # B15: `Nome.Slim`, the same sources without the bundled dictionaries.
        slim=dist/'stage'/'csharp-slim'
        if slim.exists(): shutil.rmtree(slim)
        shutil.copytree(stage,slim,ignore=shutil.ignore_patterns('bin','obj'));(slim/'src/gen/Hyphdefaults.cs').unlink()
        # D1533: the slim package says what it leaves out.
        proj=slim/'Nome.csproj';proj.write_text(re.sub(r'<Description>(.*?)\.</Description>',r'<Description>\1. Nome without the bundled hyphenation dictionaries (register them as resource packs).</Description>',proj.read_text(),count=1))
        run('dotnet','pack','-c','Release','--nologo','-v','quiet','-p:PackageId=Nome.Slim','-o',out,cwd=slim)
        return [out/f'Nome.{v}.nupkg',out/f'Nome.{v}.snupkg',out/f'Nome.Slim.{v}.nupkg',out/f'Nome.Slim.{v}.snupkg']
    if host=='fonts':
        put(ROOT/'sdk/fonts/package.json',stage/'package.json');put(ROOT/'sdk/fonts/index.mjs',stage/'index.mjs');fonts(stage/'fonts')
        # D1595: its own README, not the engines' (emon's sidecar npm packages each have one).
        put(ROOT/'sdk/fonts/README.md',stage/'README.md')
        return npm_pack(stage,out)
    if host=='hyphenation':
        # D1459: @3sln/nome-hyphenation, the bundled dictionaries' registry blob
        # for WebAssembly (sdk/hyphenation/prepare.py packs it).
        run(sys.executable,ROOT/'sdk/hyphenation/prepare.py',stage)
        made=sorted(stage.glob('3sln-nome-hyphenation-*.tgz'));assert [p.name for p in made]==[f'3sln-nome-hyphenation-{v}.tgz'],made
        put(made[0],out/made[0].name);return [out/made[0].name]
    if host=='font-packs':
        # D1459: the nine optional Noto packages @3sln/nome-fonts-NAME, each
        # from its pinned upstream face and licence (sdk/font-packs/prepare.py
        # checks length and SHA-256). Downloads land in .cache/font-packs-src.
        manifest=json.loads((ROOT/'release/font-packs.json').read_text());cache=ROOT/'.cache/font-packs-src';cache.mkdir(parents=True,exist_ok=True)
        def fetch(pin,name):
            dst=cache/name
            if dst.exists() and dst.stat().st_size==pin['bytes'] and hashlib.sha256(dst.read_bytes()).hexdigest()==pin['sha256']:return
            from urllib.request import urlopen
            print('fetch',pin['url'],flush=True)
            with urlopen(pin['url'],timeout=120) as r:data=r.read(pin['bytes']+1)
            assert len(data)==pin['bytes'] and hashlib.sha256(data).hexdigest()==pin['sha256'],('pinned length/SHA-256',name)
            dst.write_bytes(data)
        made=[]
        for name,row in manifest['packs'].items():
            fetch(row['source'],row['file']);fetch(manifest['licenses'][row['license']],row['license']+'-LICENSE')
            run(sys.executable,ROOT/'sdk/font-packs/prepare.py',name,stage,'--cache',cache)
            made+=npm_pack(stage/('nome-fonts-'+name),out)
        assert [p.name for p in made]==[f'3sln-nome-fonts-{n}-{v}.tgz' for n in manifest['packs']],made
        return made
    if host=='packs':
        # B15: the resource packs, each its own artifact. Members come from
        # the vendored copies or .cache/resource-packs (tools/resource_packs.py
        # build fills it from the pinned URLs); a pack whose members are not
        # there is skipped and said, so a hermetic run still checks the rest.
        import resource_packs
        rows=resource_packs.catalogue();made=[]
        for name in resource_packs.definitions()['packs']:
            try: data=resource_packs.write(name,offline=True)
            except LookupError as e: print('skip pack',name,'--',e,flush=True);continue
            pinned=rows['pack/'+name]
            assert len(data)==int(pinned['bytes']) and hashlib.sha256(data).hexdigest()==pinned['sha256'],('pack differs from release/resources.tsv',name)
            dst=out/f'nome-pack-{name}-{v}.nomepack';dst.write_bytes(data);made.append(dst)
        assert any('hyphenation-bundled' in p.name for p in made),'the bundled pack is vendored and always built'
        # D1459: the release (packs.yml) fetches every member first and needs every pack.
        if os.environ.get('NOME_PACKS_REQUIRE_ALL')=='1':
            assert len(made)==len(resource_packs.definitions()['packs']),'NOME_PACKS_REQUIRE_ALL: a pack was skipped'
        return made
        return made
    if host=='js':
        for name in ['package.json','nome.mjs','nome.d.ts']:put(ROOT/'sdk/js'/name,stage/name)
        rust_tree(stage/'wasm', 'host/wasm/src/lib.rs',wasm=True)
        tc=os.environ.get('NOME_WASM_TOOLCHAIN')
        if not tc:
            def has_wasm(t):
                result=subprocess.run(['rustup','target','list','--installed','--toolchain',t],text=True,capture_output=True)
                return result.returncode==0 and 'wasm32-unknown-unknown' in result.stdout.splitlines()
            active=subprocess.run(['rustup','show','active-toolchain'],text=True,capture_output=True).stdout.split()
            tc=next((t for t in ['nightly','stable']+active[:1] if has_wasm(t)),None)
        assert tc,'install wasm32-unknown-unknown for a rustup toolchain'
        run('rustup','run',tc,'rustc','--target','wasm32-unknown-unknown','--crate-type','cdylib','--edition','2021','-O','-A','warnings','--cfg','feature="slim"','-o',stage/'nome.wasm',stage/'wasm/src/lib.rs')
        # D1498: the threaded module beside it (wasm32-wasip1-threads, stable std
        # with atomics), which `load(path, {threads})` reads; wasi-libc's reactor
        # start sets up the leader thread, the memory may grow to 4 GiB.
        ttc=os.environ.get('NOME_WASM_THREADS_TOOLCHAIN')
        def reactor(t):
            result=subprocess.run(['rustup','run',t,'rustc','--target','wasm32-wasip1-threads','--print','target-libdir'],text=True,capture_output=True)
            path=Path(result.stdout.strip())/'self-contained/crt1-reactor.o'
            return path if result.returncode==0 and path.exists() else None
        if not ttc:
            active=subprocess.run(['rustup','show','active-toolchain'],text=True,capture_output=True).stdout.split()
            ttc=next((t for t in ['stable','nightly']+active[:1] if reactor(t)),None)
        assert ttc and reactor(ttc),'install wasm32-wasip1-threads for a rustup toolchain'
        run('rustup','run',ttc,'rustc','--target','wasm32-wasip1-threads','--crate-type','cdylib','--edition','2021','-O','-A','warnings','--cfg','feature="slim"',
            '-C','link-arg='+str(reactor(ttc)),'-C','link-arg=--export=_initialize','-C','link-arg=--max-memory=4294967296','-o',stage/'nome-threads.wasm',stage/'wasm/src/lib.rs')
        # D1571: the gate's pool hooks are a `--cfg nome_threads_test` build's only
        # (D1685 added the race probe and the back-to-back runs).
        for hook in [b'nome_threads_check',b'nome_threads_units',b'nome_threads_probe',b'nome_threads_churn',b'nome_threads_growth']:
            assert hook not in (stage/'nome-threads.wasm').read_bytes(),('a test hook in the production module',hook)
        return npm_pack(stage,out)
    target=native_target(target)
    if host=='cli':
        lib=stage/'rust';lib.mkdir();rust_tree(lib);common(lib);put(ROOT/'release/pkg/rust/Cargo.toml',lib/'Cargo.toml')
        cli_tree(stage/'cli')
        # the Vello backends' crates (VT-107) come from the registry; fetch, then build offline (D1745)
        run('cargo','fetch','--target',target,cwd=stage/'cli')
        run('cargo','build','--release','--offline','--target',target,cwd=stage/'cli')
        binary=stage/'cli/target'/target/'release'/('nome.exe' if 'windows' in target else 'nome')
        payload=stage/'archive';payload.mkdir();common(payload);put(binary,payload/binary.name);(payload/binary.name).chmod(0o755)
    else:
        rust_tree(stage, 'host/c/src/lib.rs' if host=='c' else 'host/pod/src/main.rs')
        payload=stage/'archive';payload.mkdir();common(payload)
        linker=['-C','linker='+os.environ['NOME_LINKER']] if os.environ.get('NOME_LINKER') else []
        if host=='c':
            # D1486: the C archive carries the static library AND the shared
            # one (libnome.so, libnome.dylib, nome.dll), which the Dart
            # package's build hook bundles as a code asset (emon's C bundle).
            # One rustc invocation, so both are the same compilation.
            put(ROOT/'host/c/nome.h',payload/'nome.h');put(ROOT/'sdk/cpp/nome.hpp',payload/'nome.hpp')
            built=stage/'cbuild';built.mkdir()
            mac=['-C','link-arg=-Wl,-install_name,@rpath/libnome.dylib'] if 'apple' in target else []
            run('rustc','--target',target,'--edition','2021','-O','-A','warnings','--crate-name','nome','--crate-type','staticlib','--crate-type','cdylib',*linker,*mac,'--out-dir',built,stage/'src/lib.rs')
            static='nome.lib' if 'msvc' in target else 'libnome.a'
            shared='nome.dll' if 'windows' in target else ('libnome.dylib' if 'apple' in target else 'libnome.so')
            for name in [static,shared]: put(built/name,payload/name)
        else:
            output=payload/('nome-pod.exe' if 'windows' in target else 'nome-pod')
            run('rustc','--target',target,'--edition','2021','-O','-A','warnings',*linker,'-o',output,stage/'src/main.rs')
            output.chmod(0o755)
    # D1486 (emon): the C bundle is a .tar.gz on every OS, the one format the Dart build hook reads.
    return archive(payload,out,f'nome-{host}-{v}-{target}','' if host=='c' else target)

def npm_pack(stage,out):
    result=run('npm','pack','--ignore-scripts','--json','--pack-destination',out,cwd=stage,capture=True)
    return [out/json.loads(result)[0]['filename']]

def unpack(artifact, dest):
    with (zipfile.ZipFile(artifact) if artifact.suffix=='.zip' else tarfile.open(artifact)) as z: z.extractall(dest,filter='data') if isinstance(z,tarfile.TarFile) else z.extractall(dest)
    return next(p for p in dest.iterdir() if p.is_dir())

# D1536: every consumer also checks its SDK's version accessor against the
# stamped version (`VERSION` is replaced with it).
RUST='''use nome::{Config,Engine,Medium};fn main(){assert_eq!(nome::version(),"VERSION");let c=Config::new();let pdf=Engine::new(&c).render(&std::fs::read_to_string("invoice.html").unwrap(),Medium{inline:50816,first_room:71872,next_room:71872,mode:0,dir:0}).unwrap();std::fs::write("out.pdf",pdf).unwrap();}'''
GO='''package main
import("os";nome "github.com/3sln/nome/go")
func main(){if nome.Version()!="VERSION"{panic(nome.Version())};s,e:=os.ReadFile("invoice.html");if e!=nil{panic(e)};g,e:=nome.New(nome.NewConfig());if e!=nil{panic(e)};p,e:=g.Render(string(s),nome.Medium{Inline:50816,FirstRoom:71872,NextRoom:71872});if e!=nil{panic(e)};if e=os.WriteFile("out.pdf",p,0600);e!=nil{panic(e)}}
'''
JAVA='''import java.nio.file.*;class Consumer { public static void main(String[] a)throws Exception {if(!com._3sln.nome.Engine.version().equals("VERSION"))throw new IllegalStateException(com._3sln.nome.Engine.version());var e=new com._3sln.nome.Engine(com._3sln.nome.Engine.newConfig());Files.write(Path.of("out.pdf"),e.render(Files.readString(Path.of("invoice.html")),new com._3sln.nome.Medium(50816,71872,71872,0,0)));}}'''
CS='''using System.IO;if(Nome.Engine.Version!="VERSION")throw new System.Exception(Nome.Engine.Version);var e=new Nome.Engine(Nome.Engine.NewConfig());File.WriteAllBytes("out.pdf",e.Render(File.ReadAllText("invoice.html"),new Nome.Medium(50816,71872,71872,0,0)));'''
JS='''import {readFile,writeFile} from 'node:fs/promises';import {loadFrom,Medium,version} from '@3sln/nome';if(version!=='VERSION')throw new Error(version);const n=await loadFrom(await readFile(new URL(import.meta.resolve('@3sln/nome/nome.wasm'))));await writeFile('out.pdf',await n.engine().render(await readFile('invoice.html','utf8'),new Medium(50816,71872,71872)));'''
JS_THREADS='''import {readFile,writeFile} from 'node:fs/promises';import {fileURLToPath} from 'node:url';import {load,Medium} from '@3sln/nome';const n=await load(fileURLToPath(import.meta.resolve('@3sln/nome/nome.wasm')),{threads:2});if(n.threads!==2)throw new Error('threads fell back: '+n.threadsFallback);await writeFile('out-threads.pdf',await n.engine().render(await readFile('invoice.html','utf8'),new Medium(50816,71872,71872)));'''
C='''#include "nome.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
int main(){FILE*f=fopen("invoice.html","rb");fseek(f,0,SEEK_END);long n=ftell(f);rewind(f);char*s=calloc(n+1,1);fread(s,1,n,f);fclose(f);nome_config*c=nome_config_new();nome_engine*e=nome_engine_new(c);nome_medium m=nome_medium_new(50816,71872,71872,0,0);int32_t len=0;const uint8_t*p=nome_render(e,s,n,m,&len);if(!p||len<5)return 1;f=fopen("out.pdf","wb");fwrite(p,1,len,f);fclose(f);nome_bytes_free(p,len);free(s);return strcmp(nome_version(),"VERSION")!=0;}
'''

# D1571: WHAT THE GUIDES DO NOT NAME IS NOT REACHABLE. Each probe is a consumer
# that names an internal -- the port and a generated module -- and must FAIL to
# build against the packaged artifact, for the reason the language gives.
def refused(args, cwd, env=None, *reasons):
    r=subprocess.run([str(a) for a in args],cwd=cwd,env=dict(ENV,**(env or {})),capture_output=True,text=True)
    out=r.stdout+r.stderr
    assert r.returncode!=0,('an internal is reachable from a consumer',args)
    for why in reasons: assert why in out,(why,out[-2000:])

def hidden_java(app, artifact):
    probe=app/'probe';text(probe/'Probe.java','class Probe{public static void main(String[] a){com._3sln.nome.Port.newCells();System.out.println(com._3sln.nome.Bundle.class);}}')
    refused([JDK/'bin/javac','-cp',artifact,'-d',probe,probe/'Probe.java'],app,None,'Port is not public in com._3sln.nome','Bundle is not public in com._3sln.nome')

def hidden_csharp(app, v):
    probe=app/'probe';run('dotnet','new','console','--no-restore','-o',probe,cwd=app)
    put(app/'NuGet.Config',probe/'NuGet.Config');text(probe/'Program.cs','Nome.Port.NewCells();System.Console.WriteLine(typeof(Nome.Bundle));')
    env={'NUGET_PACKAGES':str(app/'packages')}
    run('dotnet','add','package','Nome','--version',v,cwd=probe,env=env)
    refused(['dotnet','build','-c','Release','--no-restore'],probe,env,"'Port' is inaccessible due to its protection level","'Bundle' is inaccessible due to its protection level")

def hidden_go(app, env):
    text(app/'probe/main.go','package main\nimport port "'+MODULE+'/internal/port"\nfunc main(){_ = port.NewCells()}\n')
    refused(['go','build','./probe'],app,env,'use of internal package')

def consume(host, files, dist, snippets=None, example='invoice'):
    v=version()
    def code(name, fallback):
        return (snippets/name).read_text() if snippets else fallback.replace('VERSION',v)
    with tempfile.TemporaryDirectory(prefix='nome-consumer-') as tmp:
        app=Path(tmp);put(ROOT/f'examples/{example}/index.html',app/'invoice.html')
        if example=='financial':
            for name in ('index.html','ledger.tsv','ledger.arrow','rows.py','frame.html','row.html'):
                put(ROOT/'examples/financial'/name,app/name)
        if host=='rust':
            crate=unpack(files[0],app/'crate')
            text(app/'Cargo.toml',f'[package]\nname="consumer"\nversion="0.0.0"\nedition="2021"\n[dependencies]\nnome={{path={json.dumps(str(crate))}}}\n')
            text(app/'src/main.rs',code('rust.rs',RUST));run('cargo','run','--release','--offline','--quiet',cwd=app)
        elif host in ['go','packs']:
            # B15: the packs' consumer is a SLIM Go build registering every pack.
            zipped=files[0] if host=='go' else dist/f'go/nome-go-v{v}.zip'
            proxy=app/'proxy'/MODULE/'@v';proxy.mkdir(parents=True)
            put(zipped,proxy/f'v{v}.zip');put(ROOT/'release/pkg/go/go.mod',proxy/f'v{v}.mod')
            text(proxy/f'v{v}.info',json.dumps({'Version':'v'+v,'Time':'2026-01-01T00:00:00Z'}));text(proxy/'list','v'+v+'\n')
            text(app/'go.mod','module consumer\n\ngo 1.21\n')
            if host=='go': text(app/'main.go',code('go.go',GO))
            else:
                for f in files: put(f,app/'packs'/f.name)
                # D1534: the replacement names GO's text (it named an older one and
                # registered nothing); Pack chains, and New returns a refusal.
                main=GO.replace('VERSION',v).replace('g,e:=nome.New(nome.NewConfig())','c:=nome.NewConfig();ps,_:=os.ReadDir("packs");for _,f:=range ps{b,_:=os.ReadFile("packs/"+f.Name());c.Pack(b)};g,e:=nome.New(c)')
                assert main!=GO.replace('VERSION',v),'the packs consumer registers no pack'
                text(app/'main.go',main)
            env={'GOPROXY':(app/'proxy').as_uri(),'GOSUMDB':'off','GOMODCACHE':str(app/'modcache')}
            run('go','get',MODULE+'@v'+v,cwd=app,env=env)
            run('go','run',*(['-tags','nome_slim'] if host=='packs' else []),'.',cwd=app,env=env)
            if host=='go' and not snippets: hidden_go(app,env)
        elif host=='java':
            # Resolve the four Maven artifacts through an isolated local repository.
            artifact=dist/f'java/maven/com/3sln/nome/{v}/nome-{v}.jar'
            run(MAVEN,'--batch-mode','--no-transfer-progress','install:install-file',f'-Dfile={artifact}',f'-DpomFile={artifact.with_suffix(".pom")}',f'-Dmaven.repo.local={app}/m2',cwd=app)
            text(app/'pom.xml',f'<project xmlns="http://maven.apache.org/POM/4.0.0"><modelVersion>4.0.0</modelVersion><groupId>consumer</groupId><artifactId>consumer</artifactId><version>1</version><dependencies><dependency><groupId>com.3sln</groupId><artifactId>nome</artifactId><version>{v}</version></dependency></dependencies><properties><maven.compiler.release>21</maven.compiler.release><project.build.sourceEncoding>UTF-8</project.build.sourceEncoding></properties><build><plugins><plugin><groupId>org.apache.maven.plugins</groupId><artifactId>maven-compiler-plugin</artifactId><version>3.13.0</version></plugin></plugins></build></project>')
            text(app/'src/main/java/Consumer.java',code('Consumer.java',JAVA));run(MAVEN,'--batch-mode','--no-transfer-progress',f'-Dmaven.repo.local={app}/m2','verify',cwd=app)
            run(JDK/'bin/java','-cp',str(app/'target/classes')+os.pathsep+str(artifact),'Consumer',cwd=app)
            if not snippets: hidden_java(app,artifact)
        elif host=='csharp':
            run('dotnet','new','console','--no-restore',cwd=app)
            text(app/'Program.cs',code('Program.cs',CS));text(app/'NuGet.Config',f'<configuration><packageSources><clear/><add key="local" value="{dist}/csharp"/></packageSources></configuration>')
            run('dotnet','add','package','Nome','--version',v,cwd=app,env={'NUGET_PACKAGES':str(app/'packages')})
            run('dotnet','run','-c','Release','--no-restore',cwd=app,env={'NUGET_PACKAGES':str(app/'packages')})
            if not snippets: hidden_csharp(app,v)
        elif host in ['js','fonts','hyphenation','font-packs']:
            # D1459: an optional peer installs beside @3sln/nome and the fonts.
            text(app/'package.json','{"name":"consumer","version":"0.0.0","type":"module","private":true}')
            extra=[] if host in ['js','fonts'] else files
            run('npm','install','--offline','--ignore-scripts',dist/f'fonts/3sln-nome-fonts-{v}.tgz',dist/f'js/3sln-nome-{v}.tgz',*extra,cwd=app)
            text(app/'consumer.mjs',code('js.mjs',JS));run('node','consumer.mjs',cwd=app)
            if host=='js' and not snippets:
                # D1498: the package's threaded module, found beside nome.wasm, the same bytes.
                text(app/'threads.mjs',JS_THREADS);run('node','threads.mjs',cwd=app)
                assert (app/'out-threads.pdf').read_bytes()==(app/'out.pdf').read_bytes(),'the threaded module renders other bytes'
        elif host in ['c','pod','cli']:
            tree=unpack(files[0],app/'artifact')
            if host=='c':
                text(app/'consumer.c',code('c.c',C).replace('VERSION',v))
                flags=['-ldl','-lpthread','-lm'] if os.uname().sysname=='Linux' else []
                run('cc','-std=c11','-Werror','-I',tree,app/'consumer.c',tree/'libnome.a',*flags,'-o',app/'consumer',cwd=app)
                run(app/'consumer',cwd=app)
                # Independently compile and execute the C++ header from the archive.
                text(app/'consumer.cpp',code('cpp.cpp','#include "nome.hpp"\n#include <fstream>\n#include <iterator>\nint main(){if(nome::version()!="VERSION")return 1;std::ifstream f("invoice.html");std::string s((std::istreambuf_iterator<char>(f)),{});nome::Config c;nome::Engine e(c);auto p=e.render(s,nome::Medium(50816,71872,71872));std::ofstream o("out-cpp.pdf",std::ios::binary);o.write((char*)p.data(),p.size());}\n'))
                run('c++','-std=c++17','-Werror','-I',tree,app/'consumer.cpp',tree/'libnome.a',*flags,'-o',app/'consumer-cpp',cwd=app);run(app/'consumer-cpp',cwd=app)
                assert (app/'out.pdf').read_bytes()==(app/'out-cpp.pdf').read_bytes(),'C++ bytes'
            elif host=='pod':
                text(app/'consumer.clj',f'''(require '[babashka.pods :as pods]) (pods/load-pod "{tree}/nome-pod")
(require '[pod.nome :as n])
(assert (= "{v}" (:version (n/capabilities))))
(let [e (n/engine (n/config)) m (n/medium 50816 71872 71872 0 0) h (n/render e (slurp "invoice.html") m)]
 (with-open [o (java.io.FileOutputStream. "out.pdf")] (.write o (byte-array (map #(unchecked-byte (Integer/parseInt (apply str %) 16)) (partition 2 h))))))
''')
                if snippets:
                    text(app/'consumer.clj',code('pod.clj',''))
                run('bb',app/'consumer.clj',cwd=app,env={'NOME_POD':str(tree/'nome-pod')})
            else:
                if snippets:
                    text(app/'consumer.sh',code('cli.sh',''))
                    run('sh',app/'consumer.sh',cwd=app,env={'PATH':str(tree)+os.pathsep+ENV['PATH']})
                else: run(tree/'nome','invoice.html','-o','out.pdf',cwd=app)
                assert run(tree/'nome','--version',cwd=app,capture=True).strip()=='nome '+v
                cli_checks(tree/'nome',app)

        data=(app/'out.pdf').read_bytes();assert data.startswith(b'%PDF-'),'consumer did not render PDF'
        run('qpdf','--check',app/'out.pdf')
        extracted=re.sub(r'\s+','',subprocess.check_output(['pdftotext',str(app/'out.pdf'),'-'],text=True))
        words={'invoice':['Invoice1042','Documentengineering','$1,200.00'],
               'report':['Quarterlyreport','Revenue','$18,400','Nextsteps'],
               'financial':['Interimstatementofoperatingexpenses','Research&Development',
                            'Softwarelicences','963,660','Page5of5']}[example]
        assert all(word in extracted for word in words),f'{example} content missing'
        return data

def cli_checks(binary,app):
    # Semantic controls use actual emitted bytes and named refusal text.
    run(binary,'invoice.html','-o','plain.pdf','--setting','pdf-ua=no',cwd=app)
    run(binary,'invoice.html','-o','tagged.pdf','--setting','pdf-ua=yes',cwd=app)
    assert (app/'plain.pdf').read_bytes()!=(app/'tagged.pdf').read_bytes(),'CLI setting has no effect'
    assert b'/StructTreeRoot' in (app/'tagged.pdf').read_bytes()
    # P6.6: `--impose` is the imposition settings' shorthand, the same bytes.
    run(binary,'invoice.html','-o','booklet.pdf','--impose','booklet',cwd=app)
    run(binary,'invoice.html','-o','folio.pdf','--setting','imposition=fold','--setting','n-up=2','--setting','duplex=flip-short-edge',cwd=app)
    assert (app/'booklet.pdf').read_bytes()==(app/'folio.pdf').read_bytes(),'--impose booklet is not the folio settings'
    run(binary,'invoice.html','-o','nup.pdf','--impose','nup=4',cwd=app)
    run(binary,'invoice.html','-o','nup4.pdf','--setting','n-up=4',cwd=app)
    assert (app/'nup.pdf').read_bytes()==(app/'nup4.pdf').read_bytes(),'--impose nup=4 is not n-up=4'
    run(binary,'invoice.html','-o','unimposed.pdf','--impose','none',cwd=app)
    assert (app/'unimposed.pdf').read_bytes()==(app/'plain.pdf').read_bytes(),'--impose none moved the bytes'
    for args,word in [(['invoice.html','-o','refused.pdf','--limit','nodes=0'],'nodes'),
                      (['invoice.html','-o','refused.pdf','--limit','nodes=2147483648'],'i32'),
                      (['invoice.html','-o','refused.pdf','--setting','unknown=value'],'setting'),
                      (['invoice.html','-o','refused.pdf','--limit'],'requires'),
                      (['invoice.html','-o','refused.pdf','--bogus'],'unknown'),
                      (['invoice.html','-o','refused.pdf','--impose','trifold'],'booklet')]:
        r=subprocess.run([str(binary),*args],cwd=app,env=ENV,capture_output=True,text=True)
        assert r.returncode!=0 and word in r.stderr and not (app/'refused.pdf').exists(),('CLI refusal',args,r.stderr)
    # Root and HTTP flags exercise the stock resolvers through a real CSS load.
    css='body { color: red; background: #eee }'
    template='<!doctype html><html lang="en"><head><title>Resolver</title>CSS</head><body>Invoice 1042</body></html>'
    text(app/'inline.html',template.replace('CSS','<style>'+css+'</style>'))
    text(app/'assets/style.css',css)
    text(app/'linked.html',template.replace('CSS','<link rel="stylesheet" href="assets/style.css">'))
    run(binary,'inline.html','-o','inline.pdf',cwd=app)
    run(binary,'linked.html','-o','file.pdf','--root',app,cwd=app)
    assert (app/'inline.pdf').read_bytes()==(app/'file.pdf').read_bytes(),'CLI stock file resolver differs'
    # CLI grants preserve default private-address denial. Test it without a
    # network request; the resolver omits denied CSS rather than rendering it.
    text(app/'none.html',template.replace('CSS',''))
    text(app/'private.html',template.replace('CSS','<link rel="stylesheet" href="http://127.0.0.1/style.css">'))
    run(binary,'none.html','-o','none.pdf',cwd=app)
    run(binary,'private.html','-o','private.pdf','--allow-host','127.0.0.1',cwd=app)
    assert (app/'none.pdf').read_bytes()==(app/'private.pdf').read_bytes(),'host grant disabled private-address policy'
    # The public-address happy path uses a hermetic curl I/O substitute. DNS
    # admission, pinned peer selection and host grants still use stock Kin.
    shim=app/'transport/curl'
    text(shim, '#!/usr/bin/env python3\nimport pathlib,sys\na=sys.argv[1:]\nassert "--resolve" in a and "93.184.216.34:80:93.184.216.34" in a\npathlib.Path(a[a.index("--dump-header")+1]).write_text("HTTP/1.1 200 OK\\r\\nContent-Type: text/css\\r\\n\\r\\n")\npathlib.Path(a[a.index("--output")+1]).write_text('+repr(css)+')\n')
    shim.chmod(0o755)
    text(app/'http.html',template.replace('CSS','<link rel="stylesheet" href="http://93.184.216.34/style.css">'))
    run(binary,'http.html','-o','http.pdf','--allow-host','93.184.216.34',cwd=app,env={'PATH':str(shim.parent)+os.pathsep+ENV['PATH']})
    assert (app/'inline.pdf').read_bytes()==(app/'http.pdf').read_bytes(),'CLI stock HTTP resolver differs'


def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--host',choices=HOSTS,action='append');p.add_argument('--out',type=Path,default=ROOT/'dist');p.add_argument('--target');p.add_argument('--check',action='store_true');p.add_argument('--no-build',action='store_true');p.add_argument('--list',action='store_true');a=p.parse_args()
    if a.list:print('\n'.join(HOSTS));return
    run('bb','version','--check',version())
    dist=a.out.resolve();dist.mkdir(parents=True,exist_ok=True);hosts=a.host or DEFAULT_HOSTS
    if a.check and any(h in hosts for h in ['js','fonts','hyphenation','font-packs']):hosts=list(dict.fromkeys(hosts+['js','fonts']))
    built={}
    for host in hosts:
        if a.no_build:
            manifest=json.loads((dist/'artifacts.json').read_text());built[host]=[dist/f for f in manifest[host]]
        else:built[host]=build(host,dist,a.target)
        print('ok package',host,flush=True)
        manifest=json.loads((dist/'artifacts.json').read_text()) if (dist/'artifacts.json').exists() else {}
        manifest[host]=[str(f.relative_to(dist)) for f in built[host]];text(dist/'artifacts.json',json.dumps(manifest,indent=2)+'\n')
    manifest=json.loads((dist/'artifacts.json').read_text());files=sorted({f for group in manifest.values() for f in group})
    text(dist/'SHA256SUMS',''.join(hashlib.sha256((dist/f).read_bytes()).hexdigest()+'  '+f+'\n' for f in files))
    if a.check:
        hashes={host:hashlib.sha256(consume(host,files,dist)).hexdigest() for host,files in built.items()}
        assert len(set(hashes.values()))==1,hashes
        text(dist/'consumer-hashes.json',json.dumps(hashes,indent=2)+'\n');print('ok clean consumer invoice PDFs byte-identical:',hashes,flush=True)
if __name__=='__main__': main()
