#!/usr/bin/env python3
"""Freeze embedders' source declarations and the explicit cross-host exceptions.
Conservative: C++ inline API and option catalog bodies are frozen too. A patch
checks the previous tag's sources, so rewriting the snapshot cannot waive it.
Generated implementation modules are not an embedder API.
"""
from pathlib import Path
import argparse, collections, json, re, subprocess, sys
ROOT=Path(__file__).resolve().parents[1]
SNAP=ROOT/'api/surface.json'
PATTERNS=['host/rust/src/*.rs','host/go/*/*.go','host/java/nome/*.java','host/csharp/Nome/*.cs',
          'host/c/nome.h','sdk/cpp/nome.hpp','sdk/js/nome.d.ts','host/api-differences.txt',
          'host/pod/src/main.rs','host/cli/src/main.rs','sdk/js/package.json','sdk/fonts/package.json','kin/limits.kin','kin/settings.kin',
          'host/dart/nome/lib/*.dart','host/dart/nome/lib/src/api.dart']
def git(*args):return subprocess.check_output(['git',*args],cwd=ROOT).decode()
def clean(s):
    # Preserve string contents, particularly URLs and declaration defaults.
    return re.sub(r'"(?:\\.|[^"\\])*"|/\*.*?\*/|//[^\n]*',lambda m: m[0] if m[0].startswith('"') else ' ',s,flags=re.S)
def dart_surface(s):
    """D1486: the public declarations of a Dart library: top-level and class-member headers (brace depth 0 and 1), bodies
    dropped, `_`-private names left out. String literals are blanked first so an interpolation's braces cannot unbalance it."""
    s=re.sub(r'/\*.*?\*/|//[^\n]*','',s,flags=re.S)
    s=re.sub(r"'(?:\\.|[^'\\\n])*'|\"(?:\\.|[^\"\\\n])*\"","''",s)
    out=[];depth=0;acc=''
    def record(text):
        head=re.sub(r'\s+',' ',text).strip().split('=>')[0].strip()
        if not head or head.startswith(('import ','library','part ')):return
        if re.search(r'\b(?:class|enum|mixin|extension|typedef)\s+_',head):return
        # the declared name: before the first top-level `(` (a function or constructor; a leading record type is skipped)
        # or the last identifier before a top-level `=` (a field)
        level=0;cut=None;kind=None
        for i,c in enumerate(head):
            if c in '([{<':
                if c=='(' and level==0 and re.search(r'[\w$.]\s*$',head[:i]):cut,kind=i,'fn';break
                level+=1
            elif c in ')]}>':level-=1
            elif c=='=' and level==0:cut,kind=i,'field';break
        names=re.findall(r'[A-Za-z_$][\w$.]*',head[:cut] if cut is not None else head)
        if names and (names[-1].startswith('_') or '._' in names[-1] or names[-1].endswith('._')):return
        out.append(head)
    stack=[];parens=0  # stack: 'type' (a class/enum/mixin/extension body, whose members are API) or 'body'
    for ch in s:
        public=all(k=='type' for k in stack)
        if ch in '([':parens+=1
        elif ch in ')]':parens-=1
        if parens>0 or ch in ')]':
            if public:acc+=ch
            continue
        if ch=='{':
            if public:record(acc)
            stack.append('type' if public and re.search(r'\b(?:class|enum|mixin|extension)\b',acc) else 'body');acc=''
        elif ch=='}':
            if stack:stack.pop()
            acc=''
        elif ch==';' and public:record(acc);acc=''
        elif public:acc+=ch
    return sorted(set(out))
def extract(path,s):
    if path.endswith('.dart'):return dart_surface(s)
    if path.endswith('package.json'):
        package=json.loads(s);return [json.dumps({key:package.get(key) for key in ['name','type','exports']},sort_keys=True)]
    s=clean(s);norm=lambda x:re.sub(r'\s+',' ',x).strip()
    if path.endswith(('.h','.hpp','.d.ts')):return [norm(s)]
    if path.endswith('api-differences.txt'):return [norm(s)]
    if path.endswith('.kin'):return [norm(re.sub(r';[^\n]*','',s))]
    if path=='host/cli/src/main.rs':
        return sorted(set(re.findall(r'"(--[a-z-]+|-[oh])"',s)))+[re.search(r'const USAGE: &str = "([^"]+)"',s)[1]]
    if path.endswith('/main.rs'):
        arguments=[]
        for arm,body in re.findall(r'^        ((?:"[a-z-]+"\s*(?:\|\s*)?)+) =>(.*?)(?=^        (?:"[a-z-]+"|_ =>)|\Z)',s,re.S|re.M):
            arguments.append(norm(arm)+':'+repr(sorted(set(re.findall(r'arg\((\d+)\)\.(text|i32|i64)',body)))))
        vars=re.search(r'const VARS: &\[&str\] = &\[(.*?)\];',s,re.S)
        return sorted(arguments+re.findall(r'"([a-z-]+)"',vars[1])+[key+':'+kind for key,kind in re.findall(r'\("([a-z-]+)"\.into\(\), Json::(Str|Num|Bool)',s)]) if vars else []
    if path.endswith('.rs'):
        # Includes public fields, constants, types, traits and multi-line fn signatures.
        blocks=[norm(m[0]) for m in re.finditer(r'\bpub\s+(?:struct|enum|trait)\s+[^{}]*\{[^{}]*\}',s)]
        return sorted(blocks+[norm(m[0]) for m in re.finditer(r'\bpub\s+(?:(?:unsafe|extern\s+"[^"]+"|async)\s+)*(?:fn\s+\w+[^{};]*|(?:struct|enum|trait|type|const|mod|use)\s+[^{};]+|[a-zA-Z_]\w*\s*:[^,{}\n]+)',s)])
    if path.endswith('.go'):
        funcs=[norm(m[0]) for m in re.finditer(r'\bfunc\s+(?:\([^)]*\)\s*)?[A-Z]\w*\s*\([^{}]*?\)[^{}\n]*',s)]
        constants=[norm(m[0]) for m in re.finditer(r'^\s*[A-Z]\w*\s+(?:[\w.*\[\]]+\s+)?=[^\n]+',s,re.M)]
        types=[norm(m[0]) for m in re.finditer(r'\btype\s+[A-Z]\w*\s+(?:struct|interface)\s*\{[^}]*\}|\btype\s+[A-Z]\w*[^\n{]+|\b(?:const|var)\s+[A-Z]\w*[^\n]+',s)]
        return sorted(funcs+types+constants)
    interfaces=[norm(m[0]) for m in re.finditer(r'\bpublic\s+interface\s+[^{}]+\{[^{}]*\}',s)]
    return sorted(interfaces+[norm(m[0]) for m in re.finditer(r'\b(?:public|protected)\s+[^;{}]+',s)])
def surface(base=None):
    paths=git('ls-tree','-r','--name-only',base).splitlines() if base else [p.relative_to(ROOT).as_posix() for pat in PATTERNS for p in ROOT.glob(pat)]
    from fnmatch import fnmatch
    result={}
    for path in sorted(set(paths)):
        if not any(fnmatch(path,pat) for pat in PATTERNS) or re.search(r'(test|probe|testport)\.',path,re.I):continue
        s=git('show',f'{base}:{path}') if base else (ROOT/path).read_text()
        rows=extract(path,s)
        if rows:result[path]=rows
    return result

def difference(old,new,allow=False):
    bad=[]
    for path in sorted(old.keys()|new.keys()):
        a,b=collections.Counter(old.get(path,[])),collections.Counter(new.get(path,[]))
        for sign,rows in [('-',a-b),('+',b-a)]:
            for row in rows:
                print(sign,path,row[:240])
                if sign=='-' or not allow:bad.append((path,sign,row))
    return bad

def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--base');p.add_argument('--write',action='store_true');p.add_argument('--allow-additions',action='store_true');p.add_argument('--list',action='store_true');a=p.parse_args()
    new=surface()
    if a.write:
        SNAP.write_text(json.dumps(new,indent=2)+'\n');print('ok API surface written');return
    if a.list:print(json.dumps(new,indent=2));return
    old=surface(a.base) if a.base else json.loads(SNAP.read_text())
    if difference(old,new,a.allow_additions):raise SystemExit('FAIL embedder API differs')
    print('ok embedder declarations and host/api-differences agree')
if __name__=='__main__':main()
