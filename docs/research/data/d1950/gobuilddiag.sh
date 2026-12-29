#!/bin/sh
# D1950: D1942's gobuild.sh (D1894's gpeak.go) with a stderr line at every eager-window decline (pl-reason,
# pl-phase, pl-known) and at every write window's emit (`win-emit`). gobuilddiag.sh TREE OUTNAME
set -e
S=${S:-/private/tmp/claude-501/s/268018980778/scratchpad/d1950}; R=$1; out=$2
W=$S/gowork-$out; rm -rf "$W"; mkdir -p "$W/go"
cd "$R"
for m in $(ls gen/go); do mkdir -p "$W/go/$m"; cp "gen/go/$m/$m.go" "$W/go/$m/"; done
for h in host/go/*/; do m=$(basename "$h"); mkdir -p "$W/go/$m"; cp -R "$h". "$W/go/$m/"; done
printf 'module nome\n\ngo 1.21\n' > "$W/go/go.mod"
python3 - "$W/go/nome/eagerwin.go" <<'PY'
import sys
p = sys.argv[1]; s = open(p).read()
a = "return w.eagerDecline(), false"
assert s.count(a) == 4, s.count(a)
s = s.replace(a, '{ d1950Line("decline reason=%d phase=%d known=%d\\n", pull.PlReason(&w.st), pull.PlPhase(&w.st), pull.PlKnown(&w.st)); return w.eagerDecline(), false }')
b = "e.emitTo(p, d, writer, true)"
assert s.count(b) == 1
s = s.replace(b, b + '; d1950Line("win-emit\\n")')
open(p, 'w').write(s)
PY
printf 'package nome\n\nimport (\n\t"fmt"\n\t"os"\n)\n\nfunc d1950Line(f string, a ...any) { fmt.Fprintf(os.Stderr, f, a...) }\n' > "$W/go/nome/d1950diag.go"
mkdir -p "$W/go/gpeak"; cp "$S/src/gpeak.go" "$W/go/gpeak/main.go"
(cd "$W/go" && GOCACHE=$R/.cache/go-build go build -o "$S/bin/$out" ./gpeak)
rm -rf "$W"; echo built
