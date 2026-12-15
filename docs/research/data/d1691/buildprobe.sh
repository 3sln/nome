#!/bin/sh
# Instrumented driver-go: the largest length each kin function grows a Cells/Bytes to.
set -e
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-acfee31924e852102
D=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1691
W=$D/probe-src
export GOCACHE=$R/.cache/go-build
rm -rf $W; mkdir -p $W
cd $R
for m in $(ls gen/go); do mkdir -p $W/$m; cp gen/go/$m/$m.go $W/$m/; done
for h in host/go/*/; do m=$(basename $h); mkdir -p $W/$m; cp -R $h. $W/$m/; done
printf 'module nome\n\ngo 1.21\n' > $W/go.mod
cp kin/scripts/driver.go $W/main.go
python3 - "$W" <<'EOF'
import sys
W=sys.argv[1]
p=W+'/port/port.go'; s=open(p).read()
o='\tc.V = append(c.V, v)\n\treturn int32(len(c.V) - 1)\n'
assert o in s; s=s.replace(o,'\tc.V = append(c.V, v)\n\tif len(c.V) > c.P {\n\t\tc.P = len(c.V) + len(c.V)/32 + 1\n\t\tprobeMax(c, len(c.V))\n\t}\n\treturn int32(len(c.V) - 1)\n')
o='\t\tc.V = append(c.V, make([]int32, n)...)\n'
assert o in s; s=s.replace(o,o+'\t\tif len(c.V) > c.P { c.P = len(c.V) + len(c.V)/32 + 1; probeMax(c, len(c.V)) }\n')
o='\t\tc.V = append(c.V, from.V[at:at+n]...)\n'
assert o in s; s=s.replace(o,o+'\t\tif len(c.V) > c.P { c.P = len(c.V) + len(c.V)/32 + 1; probeMax(c, len(c.V)) }\n')
i=s.index('func BytesPush(b *Bytes, v int32) int32 {')
j=s.index('\n}\n',i)
body=s[i:j]
print(body)
s+='''
type probeRec struct { n int; fns map[string]int }
var probeTop = map[*Cells]*probeRec{}
var probeMu sync.Mutex

func probeMax(c *Cells, n int) {
	if n < 1<<18 {
		return
	}
	pc, _, _, _ := runtime.Caller(2)
	f := runtime.FuncForPC(pc).Name()
	probeMu.Lock()
	r := probeTop[c]
	if r == nil { r = &probeRec{fns: map[string]int{}}; probeTop[c] = r }
	if n > r.n { r.n = n }
	if n > r.fns[f] { r.fns[f] = n }
	probeMu.Unlock()
	probeDump()
}

var probeOnce sync.Once
func probeDump() {
	probeOnce.Do(func() {
		path := os.Getenv("PROBE_OUT")
		if path == "" { return }
		go func() {
			for {
				time.Sleep(500 * time.Millisecond)
				probeMu.Lock()
				var b strings.Builder
				for k, v := range probeTop { if v.n < 1<<20 { continue }; fmt.Fprintf(&b, "%d\\t%p", v.n, k); for f, m := range v.fns { fmt.Fprintf(&b, "\\t%s=%d", f, m) }; b.WriteString("\\n") }
				probeMu.Unlock()
				os.WriteFile(path, []byte(b.String()), 0644)
			}
		}()
	})
}
'''
o='type Cells struct {\n\tV []int32\n'
assert o in s; s=s.replace(o,o+'\tP int\n')
# imports
i=s.index('import (')
s=s[:i]+'import (\n\t"time"\n'+s[i+len('import ('):]
open(p,'w').write(s)
EOF
cd $W && go build -o $D/driver-probe . 2>&1 | head -20
echo built
