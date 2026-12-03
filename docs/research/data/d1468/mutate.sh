#!/bin/sh
# D1468 mutants, baked into a scratch copy of the emitted Go (kin's xmlread as
# generated) and judged by the xhtmltest laws. Each must turn them RED.
repo=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a84057bd60a5cbd00
W=$repo/scratchpad/d1468/go
export GOCACHE=$repo/.cache/go-build
F=$W/xmlread/xmlread.go
cd "$W"
judge() {
  if "$repo/kin/scripts/cap" 300 go test ./xhtmltest/ > "$W/u.txt" 2>&1; then echo "$1: green"; else
    echo "$1: RED"; grep -h "FAIL:\|want\|got" "$W/u.txt" | head -3 | sed 's/^/    /'; fi
}
judge baseline
mutant() { # name old new
  cp "$F" "$F.orig"
  python3 - "$F" "$2" "$3" <<'PY'
import sys
p, old, new = sys.argv[1:4]
s = open(p).read()
assert old in s, "mutant text not found: " + old
open(p, "w").write(s.replace(old, new, 1))
PY
  judge "$1"
  mv "$F.orig" "$F"
}
mutant "M1 entity text is not charged to the budget" '		if depth > 0 {' '		if depth > 99 {'
mutant "M2 a document gets no XML bit" 'dom.NodePut(nodes, 0, dom.NfDocType(), dom.DtXml())' '_ = 0'
mutant "M3 comments and PIs are never kept" '	// document mode only: an SVG image keeps neither.
	if ctlV[0] == 0 {' '	// document mode only: an SVG image keeps neither.
	if ctlV[0] >= 0 {'
mutant "M4 an SVG image keeps comments" '	// document mode only: an SVG image keeps neither.
	if ctlV[0] == 0 {' '	// document mode only: an SVG image keeps neither.
	if ctlV[0] == 99 {'
mutant "M5 a document's tags interned as an image's" '	if ctlV[0] == 0 {
		return tags.TagId(text, at, span)' '	if ctlV[0] >= 0 {
		return tags.TagId(text, at, span)'
mutant "M6 lines counted from 0" 'var line int32 = 1' 'var line int32 = 0'
mutant "M7 the budget refusal reported as not well-formed" 'xrLineCol(s, port.CellsAt(ctl, 3), err, XeEntityBudget())' 'xrLineCol(s, port.CellsAt(ctl, 3), err, XeNotWellFormed())'
mutant "M8 a document is not finished" '	dombuild.DbFinish(nodes, attrs, text, 0)' '	_ = attrs'
