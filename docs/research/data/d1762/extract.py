import sys, re, zlib, os
raw = open(sys.argv[1]).read().split()
n = int(raw[0]); pdf = bytes(int(x) for x in raw[1:1+n])
open(sys.argv[2]+'.pdf','wb').write(pdf)
os.makedirs(sys.argv[2], exist_ok=True)
conts = set(int(m) for m in re.findall(rb'/Contents (\d+) 0 R', pdf))
k=0
for m in re.finditer(rb'(\d+) 0 obj\s*<<(.*?)>>\s*stream\r?\n', pdf, re.S):
    num = int(m.group(1))
    if num not in conts: continue
    L = int(re.search(rb'/Length (\d+)', m.group(2)).group(1))
    data = pdf[m.end():m.end()+L]
    open('%s/%05d.bin' % (sys.argv[2], k), 'wb').write(zlib.decompress(data)); k+=1
print(k, 'streams')
