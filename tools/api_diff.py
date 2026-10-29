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
          'host/pod/src/main.rs','host/cli/src/main.rs','sdk/js/package.json','sdk/fonts/package.json','kin/limits.kin','kin/settings.kin']
def git(*args):return subprocess.check_output(['git',*args],cwd=ROOT).decode()
def clean(s):
    # Preserve string contents, particularly URLs and declaration defaults.
    return re.sub(r'"(?:\\.|[^"\\])*"|/\*.*?\*/|//[^\n]*',lambda m: m[0] if m[0].startswith('"') else ' ',s,flags=re.S)
def extract(path,s):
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
