#!/bin/sh
# An instrumented driver-go: gas printed per page (GAS gas boxes) and the
# largest Cells arena seen (CELLS n, each time it grows past 1.5x the last).
set -e
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a8af19933e0913499
D=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1620
W=$D/probe-src
export GOCACHE=$R/.cache/go-build
rm -rf $W; mkdir -p $W
cd $R
for m in $(ls gen/go); do mkdir -p $W/$m; cp gen/go/$m/$m.go $W/$m/; done
for h in host/go/*/; do m=$(basename $h); mkdir -p $W/$m; cp -R $h. $W/$m/; done
printf 'module nome\n\ngo 1.21\n' > $W/go.mod
cp kin/scripts/driver.go $W/main.go
python3 - <<'EOF'
W='/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1620/probe-src'
p=W+'/limits/limits.go'; s=open(p).read()
o='''	if gas > (int64(rate) * size) {
		port.LimitBreachAt(LkWork()'''
assert o in s
s=s.replace(o,'\tprintln("GAS", gas, boxes, pages)\n'+o)
open(p,'w').write(s)
p=W+'/port/port.go'; s=open(p).read()
for fn in ['func CellsPush(c *Cells, v int32) int32 {\n\tc.V = append(c.V, v)\n',]:
    assert fn in s
    s=s.replace(fn,fn+'\tprobeMax(len(c.V))\n')
o='''		c.V = append(c.V, make([]int32, n)...)\n'''
assert o in s; s=s.replace(o,o+'\t\tprobeMax(len(c.V))\n')
o='''		c.V = append(c.V, from.V[at:at+n]...)\n'''
assert o in s; s=s.replace(o,o+'\t\tprobeMax(len(c.V))\n')
s+='''
var probeTop = 1 << 16

func probeMax(n int) {
	if n > probeTop {
		probeTop = n + n/2
		println("CELLS", n)
	}
}
'''
open(p,'w').write(s)
EOF
cd $W && go build -o $D/driver-probe .
echo built
