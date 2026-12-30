#!/bin/sh
# D1977 step probe: D1963's Go probe (gpeak.go) over a tree's gen/ and host/, with
# cascadeBatched printing each batched cascade's sibling-walk steps (kin's
# cw-memo-steps over every sheet) and its element count. stepbuild.sh TREE OUTNAME
set -e
S=${S:-/private/tmp/claude-501/s/268018980778/scratchpad/d1977/meas}; R=$1; out=$2
W=$S/gowork-$out; rm -rf "$W"; mkdir -p "$W/go"
cd "$R"
for m in $(ls gen/go); do mkdir -p "$W/go/$m"; cp "gen/go/$m/$m.go" "$W/go/$m/"; done
for h in host/go/*/; do m=$(basename "$h"); mkdir -p "$W/go/$m"; cp -R "$h". "$W/go/$m/"; done
printf 'module nome\n\ngo 1.21\n' > "$W/go/go.mod"
printf 'package nome\n\nfunc ObserveDecline(f func(int32, int32)) { declineProbe = f }\n' > "$W/go/nome/zz_decline.go"
python3 - "$W/go/nome/document.go" <<'PY'
import sys
p = sys.argv[1]; s = open(p).read()
a = "\tcascadeloop.CwBatchesEnd(c[0], c[1], c[7], c[6], d.Nodes, b[6], b[0], b[1],\n"
assert s.count(a) == 1
s = s.replace(a, "\t{\n\t\tvar st int64\n\t\tfor w := range d.sheets {\n\t\t\tst += int64(uint32(cascadeloop.CwMemoSteps(b[6], int32(w))))\n\t\t}\n\t\tfmt.Fprintf(os.Stderr, \"memo-steps %d els %d\\n\", st, n)\n\t}\n" + a)
for imp in ['"fmt"', '"os"']:
    if '\t' + imp + '\n' not in s:
        s = s.replace('import (\n', 'import (\n\t' + imp + '\n', 1)
open(p, 'w').write(s)
PY
mkdir -p "$W/go/gpeak"; cp "$S/src/gpeak.go" "$W/go/gpeak/main.go"
(cd "$W/go" && GOCACHE=$R/.cache/go-build go build -o "$S/bin/$out" ./gpeak)
rm -rf "$W"; echo built
