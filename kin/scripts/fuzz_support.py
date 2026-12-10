"""Local-only C4 builders. Everything is compiled from current emitted sources."""
from pathlib import Path
import hashlib, os, shutil, subprocess
REPO=Path(__file__).resolve().parents[2]
TARGETS=('HTMLTokenizer','HTMLTree','CSSTokenizer','CSSParser','SFNT','CFF','GSUB','GPOS','WOFF','WOFF2','Brotli','Inflate','PNG','GIF','WebP','JPEG','JP2','SVG','DataURL','Render','FontRender')

def disk():
    assert shutil.disk_usage(REPO).free>=10*1024**3,'STOP disk floor'

def run(args,**kw):
    return subprocess.run(list(map(str,args)),check=True,**kw)

def copy(src,dst):
    dst.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(src,dst)

def go_sources(w):
    disk();w.mkdir(parents=True,exist_ok=True)
    for src in (REPO/'gen/go').glob('*/*.go'):copy(src,w/src.relative_to(REPO/'gen/go'))
    for src in (REPO/'host/go').iterdir():
        if src.is_dir():shutil.copytree(src,w/src.name,dirs_exist_ok=True)
    (w/'go.mod').write_text('module nome\n\ngo 1.21\n')
    copy(REPO/'test/fuzz/shared/fuzzlib.go',w/'fuzzharness/fuzzlib.go')
    copy(REPO/'test/fuzz/native/fuzz_test.go',w/'fuzz/fuzz_test.go')
    copy(REPO/'test/fuzz/drivers/main.go',w/'main.go')

def build_replay(w,log):
    disk();go_sources(w/'go')
    run(['go','build','-o',w/'replay-go','.'],cwd=w/'go',stdout=log,stderr=subprocess.STDOUT)
    r=w/'rust';(r/'nome').mkdir(parents=True)
    for src in (REPO/'gen/rust/nome').glob('*.rs'):copy(src,r/'nome'/src.name)
    for src,name in [('port.rs','port.rs'),('resources.rs','resources.rs'),('nome.rs','nome_api.rs'),('fontbytes.inc','fontbytes.inc')]:copy(REPO/'host/rust/src'/src,r/name)
    (r/'nome.rs').write_text(''.join('pub mod '+src.stem+';\n' for src in sorted((r/'nome').glob('*.rs'))))
    run([REPO/'kin/scripts/font-assets',r/'fonts'],stdout=log,stderr=subprocess.STDOUT)
    copy(REPO/'test/fuzz/drivers/main.rs',r/'main.rs')
    run(['rustc','--edition','2021','-C','opt-level=3','-C','codegen-units=1','-o',w/'replay-rust','main.rs'],cwd=r,stdout=log,stderr=subprocess.STDOUT)
    j=w/'java';(j/'nome').mkdir(parents=True)
    for root in ('gen/java/nome','host/java/nome'):
        for src in (REPO/root).glob('*.java'):copy(src,j/'nome'/src.name)
    run([REPO/'kin/scripts/font-assets',j/'nome/fonts'],stdout=log,stderr=subprocess.STDOUT)
    copy(REPO/'test/fuzz/drivers/FuzzReplay.java',j/'FuzzReplay.java')
    jdk=Path(os.environ.get('NOME_JDK','/opt/homebrew/opt/openjdk'))
    run([jdk/'bin/javac','-encoding','UTF-8','-nowarn','-d',j,*sorted((j/'nome').glob('*.java')),'FuzzReplay.java'],cwd=j,stdout=log,stderr=subprocess.STDOUT)
    c=w/'cs';c.mkdir()
    for root in ('gen/csharp/Nome','host/csharp/Nome'):
        for src in (REPO/root).glob('*.cs'):copy(src,c/src.name)
    run([REPO/'kin/scripts/font-assets',c/'fonts','csharp'],stdout=log,stderr=subprocess.STDOUT)
    copy(REPO/'test/fuzz/drivers/FuzzReplay.cs',c/'Program.cs')
    (c/'cs.csproj').write_text('<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net10.0</TargetFramework><Nullable>disable</Nullable><NoWarn>$(NoWarn);CS1717;CS0164;CS0162;CS0219</NoWarn><Optimize>true</Optimize></PropertyGroup></Project>')
    run(['dotnet','build','-v','q','-c','Release','-o',c/'out'],cwd=c,stdout=log,stderr=subprocess.STDOUT)
    # Managed heaps are capped like Java's -Xmx384m: the RSS bound is about
    # nome's working set, not how lazily a collector returns memory (D1204).
    return {'go':[w/'replay-go'],'rust':[w/'replay-rust'],'java':[jdk/'bin/java','-Xmx384m','-cp',j,'com._3sln.nome.FuzzReplay'],'csharp':['env','DOTNET_GCHeapHardLimit=0x18000000','dotnet',c/'out/cs.dll']}

def source_hash():
    h=hashlib.sha256()
    names=subprocess.check_output(['git','ls-files','-z','kin','gen','host','test/fuzz'],cwd=REPO).decode().split('\0')
    for name in sorted(n for n in names if n):
        p=REPO/name
        if p.suffix in ('.kin','.go','.rs','.java','.cs','.py') or p.name in ('fuzz-native','fuzz-replay','fuzz-seeds'):
            h.update(name.encode()+b'\0'+p.read_bytes())
    return h.hexdigest()
