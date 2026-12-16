import subprocess, sys
S='/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1746/'
lines=open(S+'f60.html').read().split('\n')
head=[i for i,l in enumerate(lines) if l.startswith('<body>')][0]
items=[lines[i] for i in range(head+1,len(lines)) if lines[i].startswith('<div class="f')][:52]
def fails(its):
    open(S+'b.html','w').write('\n'.join(lines[:head+1]+its+['</body></html>']))
    r=subprocess.run([S+'pnew',S+'b.html','20'],capture_output=True,text=True).stdout
    return not r.startswith('settled')
assert fails(items)
# drop chunks from the front
cur=items
chunk=16
while chunk>=1:
    i=0
    while i < len(cur)-1:
        t=cur[:i]+cur[i+chunk:]
        if len(t)>=1 and fails(t): cur=t
        else: i+=chunk
    chunk//=2
print(len(cur))
open(S+'min.html','w').write('\n'.join(lines[:head+1]+cur+['</body></html>']))
print('\n'.join(cur))
