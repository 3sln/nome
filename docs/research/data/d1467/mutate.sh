#!/bin/sh
# D1467 mutants, baked into a scratch copy of the generated Go (the kin
# functions as emitted) and judged by the dombuild unit tests and the probe
# (the engine rows' questions). Each mutant must turn one of them RED.
repo=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a84057bd60a5cbd00
W=$repo/scratchpad/d1467/go
export GOCACHE=$repo/.cache/go-build
probe_keep=$W/probe/main.go
cp "$probe_keep" "$repo/scratchpad/d1467/probe.go.keep"
rm -rf "${W:?}"
mkdir -p "$W/probe"
cp "$repo/scratchpad/d1467/probe.go.keep" "$W/probe/main.go"
cd "$repo"
for m in $(ls gen/go); do mkdir -p "$W/$m"; cp "gen/go/$m/$m.go" "$W/$m/"; done
for h in host/go/*/; do m=$(basename "$h"); mkdir -p "$W/$m"; cp -R "$h". "$W/$m/"; done
printf 'module nome\n\ngo 1.21\n' > "$W/go.mod"
mv "$W/dombuildtest/dombuildtest.go" "$W/dombuildtest/dombuildtest_test.go"
echo "package dombuildtest" > "$W/dombuildtest/doc.go"
cd "$W"
judge() {
  u=green; p=green
  "$repo/kin/scripts/cap" 300 go test ./dombuildtest/ > "$W/u.txt" 2>&1 || u=RED
  "$repo/kin/scripts/cap" 300 go run ./probe > "$W/p.txt" 2>&1 || p=RED
  echo "$1: unit=$u probe=$p"
  grep -h "FAIL\|want\|got" "$W/u.txt" "$W/p.txt" | head -4 | sed 's/^/    /'
}
judge baseline
mutant() { # name file python-replace-old python-replace-new
  cp "$2" "$2.orig"
  python3 - "$2" "$3" "$4" <<'PY'
import sys
p, old, new = sys.argv[1:4]
s = open(p).read()
assert old in s, "mutant text not found: " + old
open(p, "w").write(s.replace(old, new, 1))
PY
  judge "$1"
  mv "$2.orig" "$2"
}
mutant "M1 name-folds ignores the document's kind" dom/dom.go \
  'if DocXml(nodes) == 1 {' 'if DocXml(nodes) == 99 {'
mutant "M2 SVG names never take their adjusted spelling" dombuild/dombuild.go \
  'if space != dom.NsSvg() {
		return -1
	}' 'return -1
	if space != dom.NsSvg() {
		return -1
	}'
mutant "M3 xml:lang not preferred by :lang()" selectors/selectors.go \
  'if dom.AttrAt(attrs, at, dom.AfNs()) == dom.AnXml() {' 'if dom.AttrAt(attrs, at, dom.AfNs()) == 99 {'
mutant "M4 a document takes a second root" dombuild/dombuild.go \
  'if (pk == dom.NkDocument()) && (ck == dom.NkElement()) {' 'if (pk == dom.NkDocument()) && (ck == 99) {'
mutant "M5 a template keeps its children" dombuild/dombuild.go \
  '(dom.NodeAt(nodes, n, dom.NfTag()) == tags.TagTemplate())' '(dom.NodeAt(nodes, n, dom.NfTag()) == 99)'
mutant "M6 a namespaced rule is not in the exact-name bucket" cascadeloop/cascadeloop.go \
  'typed+2) != 100) || (dom.DocXml(nodes) == 1)' 'typed+2) != 100) || (dom.DocXml(nodes) == 99)'
mutant "M6a an :is() type alternative is not in the exact-name bucket" cascadeloop/cascadeloop.go \
  't+2) != 100) || (dom.DocXml(nodes) == 1)' 't+2) != 100) || (dom.DocXml(nodes) == 99)'
mutant "M7 adjacent text stays apart" dombuild/dombuild.go \
  'dbMerge(nodes, text, c, next)' 'c = next'
