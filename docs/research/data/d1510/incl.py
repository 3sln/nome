import sys,re,collections
path=sys.argv[1]; n=int(sys.argv[2]) if len(sys.argv)>2 else 80
flt=sys.argv[3] if len(sys.argv)>3 else None
lines=open(path).read().split('\n')
end=next(i for i,l in enumerate(lines) if l.startswith('Total number in stack'))
pat=re.compile(r'^([ +!:|]*)(\d+) (\S+)')
stack=[]; inc=collections.Counter(); self_=collections.Counter(); total=0
rows=[]
for l in lines[:end]:
    m=pat.match(l)
    if not m: continue
    rows.append((len(m.group(1)),int(m.group(2)),re.sub(r'::h[0-9a-f]{16}$','',m.group(3)).replace('main::nome::','').replace('__inner','')))
for idx,(d,c,name) in enumerate(rows):
    while stack and stack[-1][0]>=d: stack.pop()
    if name=='main' and total==0: total=c
    if flt and not any(flt in s[1] for s in stack) and flt not in name:
        stack.append((d,name)); continue
    if not any(s[1]==name for s in stack): inc[name]+=c
    # self = c - sum children
    stack.append((d,name))
# self counts
for idx,(d,c,name) in enumerate(rows):
    ch=0; j=idx+1
    while j<len(rows) and rows[j][0]>d:
        if rows[j][0]==min(r[0] for r in rows[idx+1:j+1]) : pass
        j+=1
print('main total',total)
for k,v in inc.most_common(n):
    print(f'{v:6d} {100*v/total:5.1f}% {k}')
