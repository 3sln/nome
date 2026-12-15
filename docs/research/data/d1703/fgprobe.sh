#!/bin/sh
# D1703 probe: a Go driver whose fg-windows/fg-bands compare the model before
# and after the in-place `fg-content`, cell for cell, and print a line to
# stderr for every call (FGPROBE same|differ cells).
set -e
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a5d75d022276ada4f
D=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1702
W=$D/fgprobe-src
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
p=W+'/flowpage/flowpage.go'; s=open(p).read()
o='\tfgContent(model, boxes, kids, root, width, dir, widths)\n'
assert s.count(o)==2
s=s.replace(o,'\tprobeBefore := append([]int32(nil), model.V...)\n'+o+'\tprobeCompare(probeBefore, model)\n')
s+='''
func probeCompare(before []int32, model *port.Cells) {
	n := 0
	if len(before) != len(model.V) {
		n = -1
	} else {
		for i := range before {
			if before[i] != model.V[i] {
				n++
			}
		}
	}
	if n == 0 {
		os.Stderr.WriteString("FGPROBE same\\n")
	} else {
		os.Stderr.WriteString("FGPROBE differ " + strconv.Itoa(n) + "\\n")
	}
}
'''
i=s.index('import (')
s=s[:i]+'import (\n\t"os"\n\t"strconv"\n'+s[i+len('import ('):]
open(p,'w').write(s)
EOF
cd $W && go build -o $D/driver-fgprobe . 2>&1 | head -20
echo built
