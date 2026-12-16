import sys, subprocess, os
# pages.py STREAM: decode the driver's decimal stream to a PDF beside it in chunks, qpdf's page count, delete.
src = sys.argv[1]; dst = src + '.pdf'
with open(src, 'rb') as f, open(dst, 'wb') as o:
    rest = b''; first = True
    while True:
        chunk = f.read(1 << 24)
        if not chunk:
            toks = rest.split()
        else:
            data = rest + chunk
            cut = max(data.rfind(b' '), data.rfind(b'\n'))
            toks = data[:cut].split(); rest = data[cut:]
        if first and toks:
            toks = toks[1:]; first = False
        o.write(bytes(int(t) for t in toks))
        if not chunk:
            break
r = subprocess.run(['qpdf', '--show-npages', dst], capture_output=True, text=True)
os.remove(dst)
print(r.stdout.strip() or 0)
