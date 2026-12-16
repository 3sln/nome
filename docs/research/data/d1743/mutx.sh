#!/bin/sh
# mutx.sh NAME KEEP...: the poison of only the KEEP loops (s fs lc ls xs is), 80 pages ahead.
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1743
R=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a983839effd545cc1
export GOCACHE=$R/.cache/go-build
name=$1; shift
m='s|\(\(page/pjwindow.PwPages\(\)\)\*pjwindow.PwPages\(\)\)-1, mainModel|((page/pjwindow.PwPages())*pjwindow.PwPages())+80 /*MUTMARK*/, mainModel|;'
for v in s fs lc ls xs is; do
  keep=0; for k in "$@"; do [ "$k" = "$v" ] && keep=1; done
  [ $keep = 0 ] && m="$m s|for k < $v \\{|for k < 0*$v {|;"
done
MUTF=footflow/footflow.go MUT="$m" "$R/kin/scripts/cap" 300 sh "$S/bin/buildmut0.sh" "$R" "$S/bin/mut-$name" > "$S/bin/mut-$name.build" 2>&1
for i in "$S/in/single500.html" "$S/in/split500.html"; do
  NOME_RENDER_LAZY=1 "$R/kin/scripts/cap" 300 "$S/bin/mut-$name" --stage=render "$i" > "$S/bin/mut-out-$name.txt" 2> "$S/bin/mut-err-$name.txt"
  rc=$?
  echo "$name $(basename "$i") rc=$rc $(grep -a -m1 'D17[0-9][0-9]\|panic:' "$S/bin/mut-err-$name.txt" | cut -c1-120) marks=$(head -1 "$S/bin/mut-$name.build")"
done
rm -f "$S/bin/mut-$name" "$S/bin/mut-out-$name.txt" "$S/bin/mut-err-$name.txt"
