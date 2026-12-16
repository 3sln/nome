import subprocess, sys, re
S = '/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1752/'
src = open(S + sys.argv[1]).read()
probe = S + (sys.argv[2] if len(sys.argv) > 2 else 'probe-new')
head, rest = src.split('<body>', 1)
rest = rest.replace('</body></html>', '')
secs = ['<h3>' + x for x in rest.split('<h3>')[1:]]
print('sections', len(secs))
def bad(ss):
    open(S + 'sm.html', 'w').write(head + '<body>' + ''.join(ss) + '</body></html>')
    r = subprocess.run([probe, S + 'sm.html'], capture_output=True, text=True).stdout
    return not r.startswith('settled')
assert bad(secs)
cur = secs
chunk = max(1, len(cur) // 2)
while chunk >= 1:
    i = 0
    while i < len(cur):
        t = cur[:i] + cur[i + chunk:]
        if t and bad(t):
            cur = t
        else:
            i += chunk
    chunk //= 2
print('kept', len(cur), [c[:12] for c in cur])
open(S + 'secmin.html', 'w').write(head + '<body>' + ''.join(cur) + '</body></html>')
