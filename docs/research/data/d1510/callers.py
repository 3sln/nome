import sys,re,collections
# usage: callers.py sample.txt funcsubstr [levels]
path,target=sys.argv[1],sys.argv[2]; lv=int(sys.argv[3]) if len(sys.argv)>3 else 1
lines=open(path).read().split('\n')
end=next(i for i,l in enumerate(lines) if l.startswith('Total number in stack'))
tree=lines[:end]
pat=re.compile(r'^([ +!:|]*)(\d+) (\S+)')
stack=[]
agg=collections.Counter()
for l in tree:
    m=pat.match(l)
    if not m: continue
    depth=len(m.group(1)); cnt=int(m.group(2)); name=m.group(3)
    name=re.sub(r'::h[0-9a-f]{16}$','',name).replace('main::nome::','')
    while stack and stack[-1][0]>=depth: stack.pop()
    if target in name and not any(target in s[1] for s in stack):
        key=' < '.join(s[1] for s in stack[-lv:][::-1])
        agg[key]+=cnt
    stack.append((depth,name))
tot=sum(agg.values())
print('total',tot)
for k,v in agg.most_common(25): print(v,k)
