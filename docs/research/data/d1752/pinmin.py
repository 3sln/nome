import subprocess, sys
S='/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1752/'
src=sys.argv[1]; probe=sys.argv[2] if len(sys.argv)>2 else 'probe-new'
lines=open(S+src).read().split('\n')
head=[i for i,l in enumerate(lines) if l.startswith('<body>')][0]
items=[lines[i] for i in range(head+1,len(lines)) if lines[i].startswith('<div class="f')]
def pins(its):
    open(S+'b.html','w').write('\n'.join(lines[:head+1]+its+['</body></html>']))
    r=subprocess.run([S+probe,S+'b.html'],capture_output=True,text=True).stdout.split()
    if not r or r[0]!='settled': return 99
    return int(r[r.index('pins')+1])
def bad(its): return pins(its)>0
# shortest failing prefix
lo,hi=1,len(items)
assert bad(items)
while lo<hi:
    m=(lo+hi)//2
    if bad(items[:m]): hi=m
    else: lo=m+1
cur=items[:lo]
print('prefix',lo)
chunk=16
while chunk>=1:
    i=0
    while i < len(cur):
        t=cur[:i]+cur[i+chunk:]
        if len(t)>=1 and bad(t): cur=t
        else: i+=chunk
    chunk//=2
print(len(cur), pins(cur))
open(S+'pinmin.html','w').write('\n'.join(lines[:head+1]+cur+['</body></html>']))
