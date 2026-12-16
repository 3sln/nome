#!/bin/bash
# mkprobe.sh out [overlaydir]: build the probe against the worktree's gen/go,
# with files from overlaydir/<m>/<m>.go replacing them (a main snapshot).
S=/private/tmp/claude-501/-Users-raystubbs-Projects--3sln-nome/aa0e798a-4fbb-4cd5-a29e-fc749290701e/scratchpad/d1752
W=/Users/raystubbs/Projects/@3sln/nome/.claude/worktrees/agent-a9cce027a93644cad
out=$1; ov=$2
export GOCACHE=$W/.cache/go-build
work=$S/pw-$$
rm -rf $work; mkdir -p $work
for m in $(ls $W/gen/go); do mkdir -p $work/$m; cp $W/gen/go/$m/$m.go $work/$m/; done
if [ -n "$ov" ]; then
  for f in $ov/*/*.go; do m=$(basename $(dirname $f)); cp $f $work/$m/; done
fi
for h in $W/host/go/*/; do m=$(basename $h); mkdir -p $work/$m; cp -R $h. $work/$m/; done
printf 'module nome\n\ngo 1.21\n' > $work/go.mod
cp $S/probe-main.go.txt $work/main.go
cd $work && go build -o $out . && echo built $out
rm -rf $work
