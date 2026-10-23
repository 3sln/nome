#!/usr/bin/env python3
"""Regenerate RFC 7932 static tables from pinned MIT upstream data."""
import re, pathlib, ast, tempfile, urllib.request
# MIT data only. Decoder algorithm lives in kin/brotli.kin.
UPSTREAM = "2e2bcf17ae7115d84ef6588d9a3651cc987d73e7"
work = tempfile.TemporaryDirectory(prefix="nome-brotli-tables-")
p = pathlib.Path(work.name)
for name in ("dictionary_inc.h", "context.c", "transform.c"):
    url = f"https://raw.githubusercontent.com/google/brotli/{UPSTREAM}/c/common/{name}"
    (p/name).write_bytes(urllib.request.urlopen(url).read())
out=''';; RFC 7932 static data. Google Brotli Authors, MIT; test/brotli/LICENSE.
;; Generated from pinned upstream sources by kin/scripts/brotlitables.py.
(ns nome.brotlidata
  (:require [nome.lang :refer [I32]]
            [nome.brotlidict0 :refer [bd-word0]]
            [nome.brotlidict1 :refer [bd-word1]]
            [nome.brotlidict2 :refer [bd-word2]]
            [nome.brotlidict3 :refer [bd-word3]]
            [kin.lang :refer [defdata defn return if < -]]))
'''
def table(name,nums):
 global out
 out+=f'\n(defdata ^:pub {name}-data\n  :emitter kin.lang/flat-array\n  :data [\n'
 for i in range(0,len(nums),24):out+='    '+' '.join(map(str,nums[i:i+24]))+'\n'
 out+=f'  ]\n  :accessors {{^I32 {name} [^I32 rt ^I32 i]}})\n'
def nums(s):return list(map(int,re.findall(r'\d+',s)))
d=p.joinpath('dictionary_inc.h').read_text().split('{',1)[1].split('}',1)[0];word=nums(d)
# Keep Java array indices within signed-short literals. Larger literals need
# distinct constant-pool entries, independently of method initializer chunking.
main=out
for part in range(4):
 out=f";; RFC 7932 dictionary bytes, Google Brotli Authors, MIT; test/brotli/LICENSE.\n(ns nome.brotlidict{part}\n  (:require [nome.lang :refer [I32]] [kin.lang :refer [defdata]]))\n"
 table('bd-word'+str(part),word[part*32768:(part+1)*32768])
 pathlib.Path(f'kin/brotlidict{part}.kin').write_text(out)
out=main+"""
(defn ^:pub ^I32 bd-word [^I32 rt ^I32 i]
  (if (< i 32768) (return (bd-word0 rt i)))
  (if (< i 65536) (return (bd-word1 rt (- i 32768))))
  (if (< i 98304) (return (bd-word2 rt (- i 65536))))
  (return (bd-word3 rt (- i 98304))))
"""
c=p.joinpath('context.c').read_text().split('{',1)[1].split('}',1)[0];table('bd-context',nums(re.sub(r'/\*.*?\*/','',c,flags=re.S)))
t=p.joinpath('transform.c').read_text();s=t.split('kPrefixSuffix[217] =',1)[1].split(';',1)[0];s=re.sub(r'/\*.*?\*/','',s,flags=re.S);b=b''.join(ast.literal_eval('b'+v) for v in re.findall(r'"(?:\\.|[^"\\])*"',s))+b'\0';assert len(b)==217;table('bd-affix',list(b))
table('bd-affix-at',[int(v,16) for v in re.findall('0x[0-9A-F]+',t.split('kPrefixSuffixMap[50] = {')[1].split('}')[0])])
s=t.split('kTransformsData[] = {')[1].split('}')[0]
def code(m):
 k=m[0].removeprefix('BROTLI_TRANSFORM_');return str({'IDENTITY':0,'UPPERCASE_FIRST':10,'UPPERCASE_ALL':11}.get(k, int(k.split('_')[-1])+(11 if 'FIRST' in k else 0) if k.startswith('OMIT') else -1))
s=re.sub('BROTLI_TRANSFORM_[A-Z_0-9]+',code,s);table('bd-transform',nums(s))
table('bd-sizebits',[0,0,0,0,10,10,11,11,10,10,10,10,10,9,9,8,7,7,8,7,7,6,6,5,5])
table('bd-offset',[0,0,0,0,0,4096,9216,21504,35840,44032,53248,63488,74752,87040,93696,100864,104704,106752,108928,113536,115968,118528,119872,121280,122016])
table('bd-clorder',[1,2,3,4,0,5,17,6,16,7,8,9,10,11,12,13,14,15])
# RFC 7932 tables 2,3,4; range values from the specification.
table('bd-blockbase',[1,5,9,13,17,25,33,41,49,65,81,97,113,145,177,209,241,305,369,497,753,1265,2289,4337,8433,16625])
table('bd-blockbits',[2,2,2,2,3,3,3,3,4,4,4,4,5,5,5,5,6,6,7,8,9,10,11,12,13,24])
table('bd-insertbase',[0,1,2,3,4,5,6,8,10,14,18,26,34,50,66,98,130,194,322,578,1090,2114,6210,22594])
table('bd-insertbits',[0,0,0,0,0,0,1,1,2,2,3,3,4,4,5,5,6,7,8,9,10,12,14,24])
table('bd-copybase',[2,3,4,5,6,7,8,9,10,12,14,18,22,30,38,54,70,102,134,198,326,582,1094,2118])
table('bd-copybits',[0,0,0,0,0,0,0,0,1,1,2,2,3,3,4,4,5,5,6,7,8,9,10,24])
table('bd-insertrange',[0,0,8,8,0,16,8,16,16]);table('bd-copyrange',[0,8,0,8,16,0,16,8,16])
table('bd-shortindex',[3,2,1,0,3,3,3,3,3,3,2,2,2,2,2,2]);table('bd-shortdelta',[0,0,0,0,-1,1,-2,2,-3,3,-1,1,-2,2,-3,3])
pathlib.Path('kin/brotlidata.kin').write_text(out)

work.cleanup()
