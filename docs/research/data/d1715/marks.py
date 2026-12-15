import sys, re
# marks.py TREE: phase markers into a copied Go tree (port.Mark), for heapmain.go.
T = sys.argv[1]
open(T + '/port/mark.go', 'w').write('''package port

var MarkHook func(string)

func Mark(s string) {
	if MarkHook != nil {
		MarkHook(s)
	}
}
''')
p = T + '/projloop/projloop.go'
s = open(p).read()
i = s.index('func pjRun(')
j = s.index('\n', i)
s = s[:j + 1] + '\tport.Mark("pj-run")\n' + s[j + 1:]
k = s.index('\tround.RdBandsBegin(hist, hix)\n', i)
s = s[:k] + '\tport.Mark("rounds")\n' + s[k:]
k = s.index('\tport.CellsRelease(tc)\n', k)
s = s[:k] + '\tport.Mark("rounds-done")\n' + s[k:]
k = s.index('\treturn port.CellsLen(pagefrags)\n', k)
s = s[:k] + '\tport.Mark("pj-run-end")\n' + s[k:]
open(p, 'w').write(s)
p = T + '/nome/document.go'
s = open(p).read()
i = s.index('func (e *Engine) emit(p *Projection, d *Document) []byte {')
j = s.index('\n', i)
s = s[:j + 1] + '\tport.Mark("emit")\n\tdefer port.Mark("emit-end")\n' + s[j + 1:]
open(p, 'w').write(s)
