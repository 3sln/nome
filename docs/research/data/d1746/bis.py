import subprocess, sys
S='/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1746/'
lines=open(S+'f60.html').read().split('\n')
head=[i for i,l in enumerate(lines) if l.startswith('<body>')][0]
body=[i for i in range(head+1,len(lines)) if lines[i].startswith('<div class="f')]
def ok(k, drop=None):
    keep=lines[:head+1]+[lines[i] for i in body[:k] if i!=drop]+['</body></html>']
    open(S+'b.html','w').write('\n'.join(keep))
    r=subprocess.run([S+'pnew',S+'b.html','40'],capture_output=True,text=True).stdout
    return r.startswith('settled'), r.strip()[:70]
lo,hi=1,len(body)
while lo<hi:
    m=(lo+hi)//2
    if ok(m)[0]: lo=m+1
    else: hi=m
print('first failing prefix', lo, ok(lo))
# then drop from start as far as possible
k=lo
start=0
print('ok at', k-1, ok(k-1))
