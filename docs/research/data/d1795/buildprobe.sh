#!/bin/sh
# Instrumented driver-go: per-arena peak lengths and sampled growth sites.
set -e
R=${R:-$(cd "$(dirname "$0")/../../../.." && pwd)}
D=${D:-${TMPDIR:-/tmp}/codex-d1795}
mkdir -p "$D"
W=$(mktemp -d "$D/probe-src.XXXXXX")
trap 'rm -rf "$W"' EXIT
export GOCACHE=${GOCACHE:-$R/.cache/go-build}
cd "$R"
for src in gen/go/*/; do
    m=$(basename "$src")
    mkdir -p "$W/$m"
    cp "$src$m.go" "$W/$m/"
done
for h in host/go/*/; do
    m=$(basename "$h")
    mkdir -p "$W/$m"
    cp -R "$h." "$W/$m/"
done
printf 'module nome\n\ngo 1.21\n' > "$W/go.mod"
cp kin/scripts/driver.go "$W/main.go"
python3 - "$W" <<'EOF'
import sys
W=sys.argv[1]
p=W+'/port/port.go'
s=open(p).read().replace('type Cells struct {','type Cells struct {\n High int')
import re
s,n=re.subn(r'(c.V = append\(c.V, .*\)\n)',r'\1 if len(c.V)>c.High {probe(c)}\n',s)
assert n==3
s+="""
var maxima = map[*Cells]string{}
var muProbe sync.Mutex
func probe(c *Cells) {
    last := c.High
    c.High=len(c.V)
    if c.High<100000 || (last>=100000 && c.High/65536==last/65536) {return}
    pc,_,_,_:=runtime.Caller(2)
    muProbe.Lock()
    maxima[c]=runtime.FuncForPC(pc).Name()
    muProbe.Unlock()
}
func Report(){
    for c,f:=range maxima {fmt.Fprintln(os.Stderr,c.High,f)}
}
"""
open(p,'w').write(s)
p=W+'/main.go'
s=open(p).read().replace('func main() {','func main() {\n defer port.Report()')
open(p,'w').write(s)
EOF
cd "$W"
go build -o "$D/driver-probe" .
